package android.icu.lang;

public final class UCharacter {
    public static boolean hasBinaryProperty(int ch, int which) {
        boolean key = ch >= '0' && ch <= '9' || ch == '#' || ch == '*';
        boolean flag = ch >= 0x1F1E6 && ch <= 0x1F1FF;
        if (which == UProperty.EMOJI) {
            return key || flag || ch >= 0x1F300 && ch <= 0x1FAFF || ch >= 0x2600 && ch <= 0x27BF || ch == 0xA9;
        }
        if (which == UProperty.EMOJI_COMPONENT) {
            return key || flag || ch >= 0x1F3FB && ch <= 0x1F3FF || ch == 0xFE0F || ch == 0x200D || ch == 0x20E3
                    || ch >= 0xE0020 && ch <= 0xE007F;
        }
        return false;
    }
}
