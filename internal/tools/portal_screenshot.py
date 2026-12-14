#!/usr/bin/env python3
"""xdg-desktop-portal Screenshot helper for Orion (embedded, called by
screenshot_portal.go).

Calls org.freedesktop.portal.Screenshot.Screenshot on the session bus and
waits for the org.freedesktop.portal.Request.Response signal on the SAME
D-Bus connection. The portal emits that signal unicast to the caller's
unique bus name, so a separate `gdbus monitor` process cannot receive it
(the first implementation did exactly that and timed out live).

Usage: portal_screenshot.py <timeout-seconds>
Prints one JSON object on stdout:
  {"code": 0, "uri": "file:///..."}   success (code 0 = user accepted)
  {"code": 1}                        cancelled by the user
  {"code": N}                        other portal failure
  {"error": "..."}                   call failed or timed out
Exit status: 0 when a Response arrived, 3 on timeout, 2 on a call error.
"""

import json
import os
import sys

from gi.repository import Gio, GLib

PORTAL_DEST = "org.freedesktop.portal.Desktop"
PORTAL_PATH = "/org/freedesktop/portal/desktop"


def main():
    timeout_sec = 25.0
    if len(sys.argv) > 1:
        try:
            timeout_sec = max(1.0, float(sys.argv[1]))
        except ValueError:
            pass

    try:
        bus = Gio.bus_get_sync(Gio.BusType.SESSION, None)
    except Exception as exc:  # no session bus
        print(json.dumps({"error": "no session bus: %s" % exc}))
        return 2

    token = "orion" + os.urandom(8).hex()
    result = {"code": None, "uri": None}
    loop = GLib.MainLoop()

    def on_response(_conn, _sender, obj_path, _iface, _signal, params):
        try:
            code, results = params.unpack()
        except Exception:
            return
        if not obj_path.endswith("/" + token):
            return  # another request's response
        result["code"] = int(code)
        if isinstance(results, dict):
            uri = results.get("uri")
            if uri:
                result["uri"] = str(uri)
        loop.quit()

    bus.signal_subscribe(
        None, "org.freedesktop.portal.Request", "Response",
        None, None, Gio.DBusSignalFlags.NONE, on_response,
    )

    options = {
        "handle_token": GLib.Variant("s", token),
        "interactive": GLib.Variant("b", False),
    }
    try:
        bus.call_sync(
            PORTAL_DEST, PORTAL_PATH,
            "org.freedesktop.portal.Screenshot", "Screenshot",
            GLib.Variant("(sa{sv})", ("", options)),
            GLib.VariantType("(o)"),
            Gio.DBusCallFlags.NONE, 15000, None,
        )
    except Exception as exc:
        print(json.dumps({"error": "Screenshot call failed: %s" % exc}))
        return 2

    def on_timeout():
        result["error"] = "timeout waiting for the portal Response"
        loop.quit()
        return False

    GLib.timeout_add(int(timeout_sec * 1000), on_timeout)
    loop.run()
    print(json.dumps(result))
    if result.get("error"):
        return 3
    if result["code"] is None:
        return 3
    return 0


if __name__ == "__main__":
    sys.exit(main())
