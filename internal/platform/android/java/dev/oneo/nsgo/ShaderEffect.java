package dev.oneo.nsgo;

import android.annotation.TargetApi;
import android.graphics.Canvas;
import android.graphics.Matrix;
import android.graphics.drawable.Drawable;
import android.util.Log;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.FrameLayout.LayoutParams;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.function.Supplier;

import dev.oneo.nsgo.NsgoView.Group;

/** Takes the pictures an effect reads and swaps its output in for the host's children. UI thread only. */
@TargetApi(29)
final class ShaderEffect {
    private static final int REACH_VIEWS_BUDGET = 256;
    private static final int MAX_SHARED_POOL = 4;
    /** Counts HardwareRenderer backdrop capture passes (single and shared) for JVM tests. */
    static long backdropCaptures;
    final ShaderNode shader;
    Group host;
    boolean contentStale = true;

    private final View owner;
    private final Supplier<View> root;
    private final View observer;
    private final ShaderPicture[] inputs = new ShaderPicture[4];
    private BackdropWatch backdropWatch;
    private ShaderPicture before;
    private int margin = -1;
    private int width, height;
    private boolean needsDraw;

    ShaderEffect(View owner, ShaderNode shader, Supplier<View> root, View observer) {
        this.owner = owner;
        this.shader = shader;
        this.root = root;
        this.observer = observer;
    }

    private Group target() {
        View view = shader.role == ShaderNode.SCREEN || shader.role == ShaderNode.SCREEN_TRANSITION ? root.get() : owner;
        return view instanceof Group ? (Group) view : null;
    }

    private boolean transition() {
        return shader.role == ShaderNode.TRANSITION || shader.role == ShaderNode.SCREEN_TRANSITION
                || shader.role == ShaderNode.NAV;
    }

    private int frozenSide() {
        return shader.backwards ? ShaderNode.TO : ShaderNode.FROM;
    }

    private int required() {
        int pictures = transition()
                ? (1 << ShaderNode.FROM) | (1 << ShaderNode.TO)
                : (1 << ShaderNode.CONTENT) | (1 << ShaderNode.BACKDROP);
        return shader.reads & pictures;
    }

    void start() {
        Group view = target();
        if (view == null || !view.isAttachedToWindow() || view.getWidth() <= 0 || view.getHeight() <= 0) return;
        if (before != null) before.close();
        before = take(null, view, shader.margin, ShaderNode.CONTENT, true);
    }

    void configure() {
        if (transition() && !shader.running) {
            detach();
            return;
        }
        if (before != null) {
            // The picture taken before the batch belongs to the side its progress starts on.
            closeInputs();
            inputs[frozenSide()] = before;
            before = null;
            shader.resetEffectFrame();
        }
        attach();
        needsDraw = true;
        dirty();
    }

    void dirty() {
        contentStale = true;
        if (backdropWatch != null) backdropWatch.invalidate();
        if (host != null) shader.postInvalidateOnAnimation();
    }

    /** Marks only the host's own content stale; changes inside host never show in its backdrop. */
    void contentDirty() {
        contentStale = true;
    }

    private void syncBackdropWatch() {
        boolean want = host != null && host.effect == this && host.isAttachedToWindow()
                && (required() & (1 << ShaderNode.BACKDROP)) != 0;
        if (want) {
            if (backdropWatch == null) backdropWatch = new BackdropWatch(host, observer);
            backdropWatch.ensureStarted(host);
        } else {
            stopBackdropWatch();
        }
    }

    private void stopBackdropWatch() {
        if (backdropWatch != null) {
            backdropWatch.stop();
            backdropWatch = null;
        }
    }

    private void attach() {
        Group next = target();
        if (next != host) {
            removeOutput();
            host = next;
        }
        if (host == null || host.effect != null && host.effect != this) return;
        if (margin != shader.margin || shader.getParent() != host) {
            margin = shader.margin;
            shader.resetEffectFrame();
            LayoutParams params = new LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT,
                    Gravity.LEFT | Gravity.TOP);
            params.setMargins(-margin, -margin, -margin, -margin);
            if (shader.getParent() != host) {
                NsgoView.detach(shader);
                host.addView(shader, params);
            } else {
                shader.setLayoutParams(params);
            }
            host.effect = this;
            shader.pictureShown = () -> {
                if (host != null) host.invalidate();
            };
            contentStale = true;
            if (backdropWatch != null) backdropWatch.invalidate();
        }
    }

    void capture() {
        captureAll(Collections.singletonList(this), null);
    }

    /** Closes and clears a surface's pooled shared backdrop recorders. */
    static void closePool(List<ShaderPicture> sharedPool) {
        if (sharedPool == null) return;
        for (int i = 0; i < sharedPool.size(); i++) {
            sharedPool.get(i).close();
        }
        sharedPool.clear();
    }

    /**
     * Captures due content and backdrop pictures across effects, sharing one
     * backdrop picture capture per cluster of nearby non-overlapping backdrop
     * readers within 2x area slack (BackdropShare.clusterBackdrops).
     */
    static void captureAll(Iterable<ShaderEffect> effects, List<ShaderPicture> sharedPool) {
        ArrayList<ShaderEffect> active = new ArrayList<>();
        ArrayList<BackdropCandidate> candidates = new ArrayList<>();
        float[] tmpValues = new float[9];
        for (ShaderEffect effect : effects) {
            if (!effect.prepareNonBackdrop()) continue;
            active.add(effect);
            if (!effect.pendingBackdropDue) continue;
            BackdropCandidate cand = effect.toBackdropCandidate(tmpValues);
            if (cand != null && sharedPool != null) {
                candidates.add(cand);
            } else {
                effect.captureOwnBackdrop();
            }
        }
        if (candidates.size() >= 2 && sharedPool != null) {
            shareBackdropCandidates(candidates, sharedPool, tmpValues);
        }
        for (int i = 0; i < candidates.size(); i++) {
            BackdropCandidate cand = candidates.get(i);
            if (!cand.handled) {
                cand.effect.captureOwnBackdrop();
            }
        }
        for (int i = 0; i < active.size(); i++) {
            active.get(i).finishCapture();
        }
        if (sharedPool != null && sharedPool.size() > MAX_SHARED_POOL) {
            for (int i = sharedPool.size() - 1; i >= 0 && sharedPool.size() > MAX_SHARED_POOL; i--) {
                ShaderPicture pic = sharedPool.get(i);
                if (!pic.isPending()) {
                    pic.close();
                    sharedPool.remove(i);
                }
            }
        }
    }

    private int pendingRequired;
    private int pendingPW, pendingPH;
    private boolean pendingBackdropDue;

    private boolean prepareNonBackdrop() {
        pendingBackdropDue = false;
        if (!shader.available() || transition() && !shader.running) {
            stopBackdropWatch();
            return false;
        }
        attach();
        if (host == null || host.effect != this || !host.isAttachedToWindow() || !host.isHardwareAccelerated()
                || host.getWidth() <= 0 || host.getHeight() <= 0) {
            stopBackdropWatch();
            return false;
        }
        syncBackdropWatch();
        if (width != host.getWidth() || height != host.getHeight()) {
            width = host.getWidth();
            height = host.getHeight();
            shader.resetEffectFrame();
            contentStale = true;
            if (backdropWatch != null) backdropWatch.invalidate();
        }
        int required = required();
        int fixed = transition() ? frozenSide() : -1;
        int pw = width + 2 * margin, ph = height + 2 * margin;
        pendingRequired = required;
        pendingPW = pw;
        pendingPH = ph;
        boolean captureContent = contentStale;
        contentStale = false;
        for (int i = 0; i < inputs.length; i++) {
            if (i == fixed || (required & (1 << i)) == 0) continue;
            ShaderPicture picture = inputs[i];
            boolean resized = picture == null || picture.width != pw || picture.height != ph;
            if (i == ShaderNode.BACKDROP) {
                boolean due = resized || backdropWatch == null || backdropWatch.due(pw, ph, margin);
                if (due) pendingBackdropDue = true;
            } else {
                if (!captureContent && !resized) continue;
                if (picture != null && (picture.width != pw || picture.height != ph)) {
                    picture.close();
                    picture = null;
                }
                ShaderPicture captured = take(picture, host, margin, i, false);
                if (inputs[i] != captured) needsDraw = true;
                inputs[i] = captured;
            }
        }
        return true;
    }

    private void captureOwnBackdrop() {
        int pw = pendingPW, ph = pendingPH;
        ShaderPicture picture = inputs[ShaderNode.BACKDROP];
        if (picture != null && (picture.isTargetOnly() || picture.width != pw || picture.height != ph)) {
            picture.close();
            picture = null;
        }
        // Mark taken before recording: any change reported while drawing makes the next frame due.
        if (backdropWatch != null) backdropWatch.taken(pw, ph, margin);
        ShaderPicture captured = take(picture, host, margin, ShaderNode.BACKDROP, false);
        if (inputs[ShaderNode.BACKDROP] != captured) needsDraw = true;
        inputs[ShaderNode.BACKDROP] = captured;
    }

    private void finishCapture() {
        if (needsDraw) {
            needsDraw = false;
            shader.inputs(inputs, pendingRequired);
        }
    }

    private void onPictureCopied() {
        shader.draw();
        if ((contentStale || (backdropWatch != null && backdropWatch.isStale())) && host != null) {
            shader.postInvalidateOnAnimation();
        }
    }

    private ShaderPicture take(ShaderPicture picture, Group view, int padding, int slot, boolean previous) {
        try {
            if (picture == null) {
                picture = new ShaderPicture(view.getWidth() + 2 * padding, view.getHeight() + 2 * padding,
                        this::onPictureCopied);
            }
            if (slot == ShaderNode.BACKDROP) backdropCaptures++;
            boolean recorded = picture.take(canvas -> {
                canvas.translate(padding, padding);
                if (slot == ShaderNode.BACKDROP) drawBehind(canvas, view);
                else view.picture(canvas, previous);
            });
            if (previous && !recorded) {
                picture.close();
                return null;
            }
            if (!recorded) {
                if (slot == ShaderNode.BACKDROP) {
                    if (backdropWatch != null) backdropWatch.invalidate();
                } else {
                    contentStale = true;
                }
            }
            return picture;
        } catch (RuntimeException e) {
            Log.w("nsgo", "shader picture capture", e);
            if (picture != null) picture.close();
            if (slot == ShaderNode.BACKDROP && backdropWatch != null) backdropWatch.invalidate();
            return null;
        }
    }

    private void closeInputs() {
        for (ShaderPicture picture : inputs) {
            if (picture != null) picture.close();
        }
        Arrays.fill(inputs, null);
    }

    private void removeOutput() {
        stopBackdropWatch();
        if (host != null && host.effect == this) {
            host.effect = null;
            host.invalidate();
        }
        shader.pictureShown = null;
        shader.resetEffectFrame();
        shader.inputs(null, 0);
        NsgoView.detach(shader);
        host = null;
    }

    void detach() {
        removeOutput();
        closeInputs();
        if (before != null) {
            before.close();
            before = null;
        }
        width = height = 0;
    }

    /** Records the surface up to view, walking its ancestors and earlier siblings in drawing order. */
    private void drawBehind(Canvas canvas, View view) {
        View surface = root.get();
        ArrayList<View> chain = new ArrayList<>();
        for (View v = view; v != null; v = v.getParent() instanceof View ? (View) v.getParent() : null) {
            chain.add(v);
            if (v == surface) break;
        }
        int last = chain.size() - 1;
        if (last <= 0 || chain.get(last) != surface) return;
        Matrix place = new Matrix(), origin = new Matrix();
        view.transformMatrixToGlobal(place);
        if (!place.invert(origin)) return;
        place.reset();
        surface.transformMatrixToGlobal(place);
        origin.preConcat(place);
        int saved = canvas.save();
        canvas.concat(origin);
        drawBehind(canvas, chain, last);
        canvas.restoreToCount(saved);
    }

    private static void drawBehind(Canvas canvas, List<View> chain, int depth) {
        ViewGroup group = (ViewGroup) chain.get(depth);
        View next = chain.get(depth - 1);
        Drawable background = group.getBackground();
        if (background != null) background.draw(canvas);
        for (int i = 0; i < group.getChildCount(); i++) {
            View child = group.getChildAt(i);
            if (child == next && depth == 1) break;
            if (child.getVisibility() != View.VISIBLE || child instanceof ShaderNode) continue;
            int saved = canvas.save();
            canvas.translate(child.getLeft() - group.getScrollX(), child.getTop() - group.getScrollY());
            canvas.concat(child.getMatrix());
            if (child.getAlpha() < 1) canvas.saveLayerAlpha(null, Math.round(child.getAlpha() * 255));
            if (child == next) drawBehind(canvas, chain, depth - 1);
            else child.draw(canvas);
            canvas.restoreToCount(saved);
            if (child == next) break;
        }
    }

    private static final class BackdropCandidate {
        final ShaderEffect effect;
        final ViewGroup surface;
        final Group host;
        final BackdropShare.Area area;
        final View[] chain; // [surface, ..., host]
        final double[] tx, ty; // cumulative pixel translation of each chain entry in surface space
        boolean handled;

        BackdropCandidate(ShaderEffect effect, ViewGroup surface, Group host, BackdropShare.Area area,
                View[] chain, double[] tx, double[] ty) {
            this.effect = effect;
            this.surface = surface;
            this.host = host;
            this.area = area;
            this.chain = chain;
            this.tx = tx;
            this.ty = ty;
        }
    }

    private static boolean pureTranslation(Matrix matrix, float[] values, double[] out) {
        if (matrix.isIdentity()) {
            out[0] = 0;
            out[1] = 0;
            return true;
        }
        matrix.getValues(values);
        if (Math.abs(values[Matrix.MSCALE_X] - 1f) > 1e-5f
                || Math.abs(values[Matrix.MSCALE_Y] - 1f) > 1e-5f
                || Math.abs(values[Matrix.MSKEW_X]) > 1e-5f
                || Math.abs(values[Matrix.MSKEW_Y]) > 1e-5f
                || Math.abs(values[Matrix.MPERSP_0]) > 1e-5f
                || Math.abs(values[Matrix.MPERSP_1]) > 1e-5f
                || Math.abs(values[Matrix.MPERSP_2] - 1f) > 1e-5f) {
            return false;
        }
        out[0] = values[Matrix.MTRANS_X];
        out[1] = values[Matrix.MTRANS_Y];
        return true;
    }

    private BackdropCandidate toBackdropCandidate(float[] tmpValues) {
        if (transition()) return null;
        int pw = pendingPW, ph = pendingPH;
        if (pw <= 0 || ph <= 0 || pw > BackdropShare.MAX_PICTURE_SIDE || ph > BackdropShare.MAX_PICTURE_SIDE) {
            return null;
        }
        View rootView = root.get();
        if (!(rootView instanceof ViewGroup) || host == null || host == rootView) return null;
        ViewGroup surface = (ViewGroup) rootView;
        ArrayList<View> rev = new ArrayList<>();
        for (View v = host; v != null; v = v.getParent() instanceof View ? (View) v.getParent() : null) {
            rev.add(v);
            if (v == surface) break;
        }
        int n = rev.size();
        if (n < 2 || rev.get(n - 1) != surface) return null;
        View[] chain = new View[n];
        for (int i = 0; i < n; i++) chain[i] = rev.get(n - 1 - i);
        double[] tx = new double[n];
        double[] ty = new double[n];
        double[] step = new double[2];
        for (int i = 1; i < n; i++) {
            View cur = chain[i];
            ViewGroup parent = (ViewGroup) chain[i - 1];
            if (cur.getVisibility() != View.VISIBLE || (i < n - 1 && cur.getAlpha() <= 0f)) return null;
            if (!pureTranslation(cur.getMatrix(), tmpValues, step)) return null;
            tx[i] = tx[i - 1] + (cur.getLeft() - parent.getScrollX()) + step[0];
            ty[i] = ty[i - 1] + (cur.getTop() - parent.getScrollY()) + step[1];
        }
        double rx = tx[n - 1] - margin;
        double ry = ty[n - 1] - margin;
        BackdropShare.Rect rect = new BackdropShare.Rect(rx, ry, pw, ph);
        if (!rect.finite()) return null;
        return new BackdropCandidate(this, surface, host, new BackdropShare.Area(rect, pw, ph), chain, tx, ty);
    }

    private static int compareCandidates(BackdropCandidate a, BackdropCandidate b) {
        int n = Math.min(a.chain.length, b.chain.length);
        for (int i = 1; i < n; i++) {
            if (a.chain[i] != b.chain[i]) {
                ViewGroup p = (ViewGroup) a.chain[i - 1];
                return Integer.compare(p.indexOfChild(a.chain[i]), p.indexOfChild(b.chain[i]));
            }
        }
        return Integer.compare(a.chain.length, b.chain.length);
    }

    private static boolean isAncestorOrSame(View anc, View v) {
        for (View cur = v; cur != null; cur = cur.getParent() instanceof View ? (View) cur.getParent() : null) {
            if (cur == anc) return true;
        }
        return false;
    }

    private static boolean viewReachesRect(View v, double baseX, double baseY, BackdropShare.Rect area,
            int[] budget, float[] tmpValues, double[] tmpTrans) {
        if (v == null || v.getVisibility() != View.VISIBLE || v.getAlpha() <= 0f || v instanceof ShaderNode) {
            return false;
        }
        if (!area.finite() || budget[0] <= 0) return true;
        budget[0]--;
        if (!pureTranslation(v.getMatrix(), tmpValues, tmpTrans)) return true;
        if (Box.bleeds(v) || v.getZ() != 0f) return true;
        double vx = baseX + tmpTrans[0];
        double vy = baseY + tmpTrans[1];
        int vw = v.getWidth(), vh = v.getHeight();
        BackdropShare.Rect own = new BackdropShare.Rect(vx, vy, vw, vh);
        if (vw > 0 && vh > 0 && own.meets(area)) return true;
        if (!(v instanceof ViewGroup)) return false;
        ViewGroup g = (ViewGroup) v;
        if (g instanceof Group && ((Group) g).effect != null) {
            int m = Math.max(((Group) g).effect.margin, 0);
            if (own.grow(m).meets(area)) return true;
        }
        // Not getClipChildren: it clips each child to the child's own box, which may lie outside g's.
        if (Box.clips(g)) {
            if (vw <= 0 || vh <= 0 || !own.meets(area)) return false;
        }
        int sx = g.getScrollX(), sy = g.getScrollY();
        for (int i = 0, count = g.getChildCount(); i < count; i++) {
            View child = g.getChildAt(i);
            if (viewReachesRect(child, vx + child.getLeft() - sx, vy + child.getTop() - sy,
                    area, budget, tmpValues, tmpTrans)) {
                return true;
            }
        }
        return false;
    }

    private static List<BackdropCandidate> keepShareableCandidates(List<BackdropCandidate> group, float[] tmpValues) {
        ArrayList<BackdropCandidate> members = new ArrayList<>(group);
        int[] budget = new int[1];
        double[] tmpTrans = new double[2];
        while (members.size() >= 2) {
            boolean[] drop = new boolean[members.size()];
            boolean changed = false;
            for (int i = 0; i < members.size(); i++) {
                if (drop[i]) continue;
                for (int j = i + 1; j < members.size(); j++) {
                    if (drop[j] || drop[i]) continue;
                    BackdropCandidate ri = members.get(i), rj = members.get(j);
                    if (isAncestorOrSame(ri.host, rj.host) || isAncestorOrSame(rj.host, ri.host)
                            || ri.area.rect.meets(rj.area.rect)) {
                        drop[j] = true;
                        changed = true;
                        continue;
                    }
                    int lca = 0;
                    int n = Math.min(ri.chain.length, rj.chain.length);
                    while (lca + 1 < n && ri.chain[lca + 1] == rj.chain[lca + 1]) lca++;
                    ViewGroup parent = (ViewGroup) ri.chain[lca];
                    double px = ri.tx[lca] - parent.getScrollX();
                    double py = ri.ty[lca] - parent.getScrollY();
                    View ca = ri.chain[lca + 1], cb = rj.chain[lca + 1];
                    budget[0] = REACH_VIEWS_BUDGET;
                    if (viewReachesRect(ca, px + ca.getLeft(), py + ca.getTop(), rj.area.rect,
                            budget, tmpValues, tmpTrans)) {
                        drop[j] = true;
                        changed = true;
                        continue;
                    }
                    budget[0] = REACH_VIEWS_BUDGET;
                    if (viewReachesRect(cb, px + cb.getLeft(), py + cb.getTop(), ri.area.rect,
                            budget, tmpValues, tmpTrans)) {
                        drop[j] = true;
                        changed = true;
                        continue;
                    }
                    int ia = parent.indexOfChild(ca), ib = parent.indexOfChild(cb);
                    for (int idx = ia + 1; idx < ib; idx++) {
                        View sib = parent.getChildAt(idx);
                        boolean isMemberBranch = false;
                        for (int k = i + 1; k < j; k++) {
                            if (!drop[k] && members.get(k).chain.length > lca + 1
                                    && members.get(k).chain[lca + 1] == sib) {
                                isMemberBranch = true;
                                break;
                            }
                        }
                        if (isMemberBranch) continue;
                        budget[0] = REACH_VIEWS_BUDGET;
                        if (viewReachesRect(sib, px + sib.getLeft(), py + sib.getTop(), ri.area.rect,
                                budget, tmpValues, tmpTrans)) {
                            int before = 0, after = 0;
                            for (int k = 0; k < members.size(); k++) {
                                if (drop[k] || members.get(k).chain.length <= lca + 1) continue;
                                int ik = parent.indexOfChild(members.get(k).chain[lca + 1]);
                                if (ik < idx) before++;
                                else if (ik > idx) after++;
                            }
                            if (before >= 2 && after < 2) drop[j] = true;
                            else drop[i] = true;
                            changed = true;
                            break;
                        }
                    }
                }
            }
            if (!changed) return members;
            ArrayList<BackdropCandidate> kept = new ArrayList<>(members.size());
            for (int i = 0; i < members.size(); i++) {
                if (!drop[i]) kept.add(members.get(i));
            }
            members = kept;
        }
        return Collections.emptyList();
    }

    private static void shareBackdropCandidates(List<BackdropCandidate> all, List<ShaderPicture> sharedPool,
            float[] tmpValues) {
        // Group by surface root (normally all candidates share rootView).
        Map<ViewGroup, ArrayList<BackdropCandidate>> bySurface = new HashMap<>();
        ArrayList<ViewGroup> surfaceOrder = new ArrayList<>();
        for (int i = 0; i < all.size(); i++) {
            BackdropCandidate c = all.get(i);
            ArrayList<BackdropCandidate> list = bySurface.get(c.surface);
            if (list == null) {
                list = new ArrayList<>();
                bySurface.put(c.surface, list);
                surfaceOrder.add(c.surface);
            }
            list.add(c);
        }
        for (int s = 0; s < surfaceOrder.size(); s++) {
            ViewGroup surface = surfaceOrder.get(s);
            ArrayList<BackdropCandidate> readers = bySurface.get(surface);
            if (readers.size() < 2) continue;
            readers.sort(ShaderEffect::compareCandidates);
            BackdropShare.Area[] areas = new BackdropShare.Area[readers.size()];
            for (int i = 0; i < readers.size(); i++) areas[i] = readers.get(i).area;
            int[][] clusters = BackdropShare.clusterBackdrops(areas, 1.0, BackdropShare.MAX_PICTURE_SIDE);
            for (int[] cluster : clusters) {
                ArrayList<BackdropCandidate> group = new ArrayList<>(cluster.length);
                for (int idx : cluster) group.add(readers.get(idx));
                shareBackdropGroup(surface, group, sharedPool, tmpValues);
            }
        }
    }

    private static void shareBackdropGroup(ViewGroup surface, List<BackdropCandidate> group,
            List<ShaderPicture> sharedPool, float[] tmpValues) {
        List<BackdropCandidate> kept = keepShareableCandidates(group, tmpValues);
        if (kept.size() < 2) return;
        BackdropShare.Area[] keptAreas = new BackdropShare.Area[kept.size()];
        for (int i = 0; i < kept.size(); i++) keptAreas[i] = kept.get(i).area;
        BackdropShare.Cut cut = BackdropShare.cutBackdrops(keptAreas, 1.0, BackdropShare.MAX_PICTURE_SIDE);
        if (cut == null) return;
        if (!BackdropShare.fitsBackdropSlack(keptAreas, cut.pw, cut.ph)) {
            if (kept.size() < group.size()) {
                int[][] subs = BackdropShare.clusterBackdrops(keptAreas, 1.0, BackdropShare.MAX_PICTURE_SIDE);
                for (int[] sub : subs) {
                    ArrayList<BackdropCandidate> subGroup = new ArrayList<>(sub.length);
                    for (int idx : sub) subGroup.add(kept.get(idx));
                    shareBackdropGroup(surface, subGroup, sharedPool, tmpValues);
                }
            }
            return;
        }
        ShaderPicture shared = acquireSharedPicture(cut.pw, cut.ph, sharedPool);
        if (shared == null) return;
        if (shared.isPending()) {
            // Coalesce while a shared capture of this size is in flight; retry on completion.
            for (int i = 0; i < kept.size(); i++) {
                BackdropCandidate c = kept.get(i);
                c.handled = true;
                if (c.effect.backdropWatch != null) c.effect.backdropWatch.invalidate();
            }
            shared.whenIdle(() -> {
                for (int i = 0; i < kept.size(); i++) {
                    ShaderEffect fx = kept.get(i).effect;
                    if (fx.host != null) fx.shader.postInvalidateOnAnimation();
                }
            });
            return;
        }
        ArrayList<ShaderPicture.Slice> slices = new ArrayList<>(kept.size());
        HashSet<View> targets = new HashSet<>(kept.size() * 2);
        HashMap<View, int[]> remaining = new HashMap<>(kept.size() * 4);
        for (int i = 0; i < kept.size(); i++) {
            BackdropCandidate c = kept.get(i);
            ShaderEffect fx = c.effect;
            int pw = c.area.pw, ph = c.area.ph;
            ShaderPicture target = fx.inputs[ShaderNode.BACKDROP];
            // A picture that recorded for itself goes: a capture of its own still in flight would land over the shared one.
            if (target == null || !target.isTargetOnly() || target.isClosed() || target.width != pw || target.height != ph) {
                if (target != null) target.close();
                target = ShaderPicture.target(pw, ph);
                fx.inputs[ShaderNode.BACKDROP] = target;
                fx.needsDraw = true;
            }
            if (fx.backdropWatch != null) fx.backdropWatch.taken(pw, ph, fx.margin);
            slices.add(new ShaderPicture.Slice(target, cut.offsets[i][0], cut.offsets[i][1], fx::onPictureCopied));
            targets.add(c.host);
            for (int k = 0; k < c.chain.length - 1; k++) {
                remaining.computeIfAbsent(c.chain[k], view -> new int[1])[0]++;
            }
            c.handled = true;
        }
        backdropCaptures++;
        boolean recorded;
        try {
            recorded = shared.takeShared(canvas -> {
                int saved = canvas.save();
                canvas.translate((float) -cut.union.x, (float) -cut.union.y);
                drawBehindCluster(canvas, surface, targets, remaining);
                canvas.restoreToCount(saved);
            }, slices);
        } catch (RuntimeException e) {
            Log.w("nsgo", "shared shader backdrop capture", e);
            recorded = false;
        }
        if (!recorded) {
            for (int i = 0; i < kept.size(); i++) {
                BackdropWatch w = kept.get(i).effect.backdropWatch;
                if (w != null) w.invalidate();
            }
        }
    }

    private static ShaderPicture acquireSharedPicture(int pw, int ph, List<ShaderPicture> sharedPool) {
        ShaderPicture pendingSameSize = null;
        int idleOtherIdx = -1;
        for (int i = 0; i < sharedPool.size(); i++) {
            ShaderPicture pic = sharedPool.get(i);
            if (pic.isClosed()) {
                sharedPool.remove(i--);
                continue;
            }
            if (pic.width == pw && pic.height == ph) {
                if (!pic.isPending()) return pic;
                if (pendingSameSize == null) pendingSameSize = pic;
            } else if (!pic.isPending() && idleOtherIdx < 0) {
                idleOtherIdx = i;
            }
        }
        if (pendingSameSize != null) return pendingSameSize;
        try {
            ShaderPicture created = new ShaderPicture(pw, ph, null);
            if (sharedPool.size() >= MAX_SHARED_POOL && idleOtherIdx >= 0) {
                sharedPool.get(idleOtherIdx).close();
                sharedPool.set(idleOtherIdx, created);
            } else {
                sharedPool.add(created);
            }
            return created;
        } catch (RuntimeException e) {
            Log.w("nsgo", "shared shader picture", e);
            return null;
        }
    }

    private static void decrementAncestors(ViewGroup from, Map<View, int[]> remaining) {
        for (View cur = from; cur != null; cur = cur.getParent() instanceof View ? (View) cur.getParent() : null) {
            int[] count = remaining.get(cur);
            if (count == null) break;
            count[0]--;
        }
    }

    private static void drawBehindCluster(Canvas canvas, ViewGroup group, Set<View> targets,
            Map<View, int[]> remaining) {
        Drawable background = group.getBackground();
        if (background != null) background.draw(canvas);
        int[] groupRem = remaining.get(group);
        if (groupRem == null || groupRem[0] <= 0) return;
        for (int i = 0; i < group.getChildCount(); i++) {
            View child = group.getChildAt(i);
            if (targets.remove(child)) {
                decrementAncestors(group, remaining);
                if (groupRem[0] <= 0) break;
                continue;
            }
            if (child.getVisibility() != View.VISIBLE || child instanceof ShaderNode) continue;
            int saved = canvas.save();
            canvas.translate(child.getLeft() - group.getScrollX(), child.getTop() - group.getScrollY());
            canvas.concat(child.getMatrix());
            if (child.getAlpha() < 1) canvas.saveLayerAlpha(null, Math.round(child.getAlpha() * 255));
            int[] childRem = remaining.get(child);
            if (childRem != null && childRem[0] > 0 && child instanceof ViewGroup) {
                drawBehindCluster(canvas, (ViewGroup) child, targets, remaining);
            } else {
                child.draw(canvas);
            }
            canvas.restoreToCount(saved);
            if (groupRem[0] <= 0) break;
        }
    }
}
