#!/usr/bin/env python3
"""Stand-ins for polkit, fprintd and logind on the bus it is started on, for NSGo's native authentication tests.

Each line of the standard input, "setting value", changes a setting and is answered with "ok":

  polkit    on or off: whether org.freedesktop.PolicyKit1 is on the bus
  action    the registered action, or none
  rule      ask, yes or no: what the action allows
  agent     on or off: whether the session has an authentication agent
  user      success, refuse, dismiss or wait: what the user does in the dialog, wait leaving it open until the check is cancelled
  hold      on or off: while on, checks without interaction wait for their answer
  unknown   how many cancellations to answer as if their check had not arrived yet
  fingers   the enrolled fingers, comma-separated, none, or reader for no reader

The answers and errors are those of polkit 126 and fprintd 1.94. Each call is appended to the file named by POLKIT_FIXTURE_LOG as one line, and "dialog" where the agent would show one.
"""
import os
import sys

import dbus
import dbus.mainloop.glib
import dbus.service
from gi.repository import GLib

AUTHORITY = "org.freedesktop.PolicyKit1.Authority"
FAILED = "org.freedesktop.PolicyKit1.Error.Failed"
settings = {"polkit": "off", "action": "none", "rule": "ask", "agent": "on", "user": "success", "hold": "off", "unknown": "0", "fingers": "reader"}


def log(*words):
    with open(os.environ["POLKIT_FIXTURE_LOG"], "a") as f:
        f.write(" ".join(str(w) for w in words) + "\n")


def failure(name, message):
    return dbus.exceptions.DBusException(message, name=name)


def result(authorized, challenge, **details):
    return dbus.Struct((dbus.Boolean(authorized), dbus.Boolean(challenge), dbus.Dictionary({"polkit." + k: v for k, v in details.items()}, signature="ss")), signature="bba{ss}")


class Authority(dbus.service.Object):
    waiting = {}
    held = []

    @dbus.service.method(AUTHORITY, in_signature="(sa{sv})sa{ss}us", out_signature="(bba{ss})", async_callbacks=("reply", "fail"), sender_keyword="sender")
    def CheckAuthorization(self, subject, action, details, flags, cancellation, reply, fail, sender=None):
        kind, keys = subject
        log("check", kind, action, int(flags), cancellation or "-")
        if kind != "system-bus-name" or keys.get("name") != sender:
            return fail(failure(FAILED, "the subject is not the caller's name on the bus: %s %s" % (kind, dict(keys))))
        if details:
            return fail(failure("org.freedesktop.PolicyKit1.Error.NotAuthorized", "Only trusted callers (e.g. uid 0 or an action owner) can use CheckAuthorization() and pass details"))
        if action != settings["action"]:
            return fail(failure(FAILED, "Action %s is not registered" % action))
        if settings["rule"] != "ask":
            return reply(result(settings["rule"] == "yes", False))
        if not flags & 1:
            if settings["hold"] == "on":
                self.held.append(lambda: reply(result(False, True)))
                return
            return reply(result(False, True))
        if settings["agent"] != "on":
            return reply(result(False, True))
        log("dialog", cancellation)
        user = settings["user"]
        if user == "wait":
            self.waiting[(sender, cancellation)] = lambda: reply(result(False, False, dismissed="true"))
        elif user == "dismiss":
            reply(result(False, False, dismissed="true"))
        else:
            reply(result(user == "success", False))

    @dbus.service.method(AUTHORITY, in_signature="s", out_signature="", sender_keyword="sender")
    def CancelCheckAuthorization(self, cancellation, sender=None):
        unknown = int(settings["unknown"])
        if unknown or (sender, cancellation) not in self.waiting:
            settings["unknown"] = str(max(0, unknown - 1))
            log("unknown", cancellation)
            raise failure(FAILED, "No such cancellation_id `%s' for name %s" % (cancellation, sender))
        log("cancel", cancellation)
        self.waiting.pop((sender, cancellation))()

    @dbus.service.method(AUTHORITY, in_signature="(sa{sv})ss", out_signature="")
    def RegisterAuthenticationAgent(self, subject, locale, path):
        if subject[0] != "unix-session" or subject[1].get("session-id") != "7":
            raise failure(FAILED, "Passed session and the session the caller is in differs. They must be equal for now.")
        if settings["agent"] == "on":
            raise failure(FAILED, "An authentication agent already exists for the given subject")
        log("register", path)

    @dbus.service.method(AUTHORITY, in_signature="(sa{sv})s", out_signature="")
    def UnregisterAuthenticationAgent(self, subject, path):
        log("unregister", path)


class Session(dbus.service.Object):
    @dbus.service.method("org.freedesktop.DBus.Properties", in_signature="ss", out_signature="v")
    def Get(self, interface, name):
        return {"Id": "7"}[name]


class Readers(dbus.service.Object):
    @dbus.service.method("net.reactivated.Fprint.Manager", in_signature="", out_signature="o")
    def GetDefaultDevice(self):
        if settings["fingers"] == "reader":
            raise failure("net.reactivated.Fprint.Error.NoSuchDevice", "No devices available")
        return dbus.ObjectPath("/net/reactivated/Fprint/Device/0")


class Reader(dbus.service.Object):
    @dbus.service.method("net.reactivated.Fprint.Device", in_signature="s", out_signature="as")
    def ListEnrolledFingers(self, username):
        log("fingers", repr(str(username)))
        if settings["fingers"] == "none":
            raise failure("net.reactivated.Fprint.Error.NoEnrolledPrints", "Failed to discover prints")
        return dbus.Array(settings["fingers"].split(","), signature="s")


dbus.mainloop.glib.DBusGMainLoop(set_as_default=True)
bus = dbus.SessionBus()
authority = Authority(bus, "/org/freedesktop/PolicyKit1/Authority")
session = Session(bus, "/org/freedesktop/login1/session/auto")
readers = Readers(bus, "/net/reactivated/Fprint/Manager")
reader = Reader(bus, "/net/reactivated/Fprint/Device/0")
bus.request_name("org.freedesktop.login1")
bus.request_name("net.reactivated.Fprint")


def command(*_):
    line = sys.stdin.readline()
    if not line:
        loop.quit()
        return False
    key, value = line.split()
    settings[key] = value
    if key == "polkit":
        (bus.request_name if value == "on" else bus.release_name)("org.freedesktop.PolicyKit1")
    if key == "hold" and value == "off":
        while authority.held:
            authority.held.pop()()
    print("ok", flush=True)
    return True


GLib.io_add_watch(sys.stdin, GLib.IO_IN | GLib.IO_HUP, command)
print("ready", flush=True)
loop = GLib.MainLoop()
loop.run()
