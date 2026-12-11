#!/system/bin/sh
# On a dedicated device: install this app, then adb shell sh -s < check.sh.
set -eu
pkg=dev.mygo.test.backcheck
key=font_weight_adjustment
state=/data/local/tmp/mygo-backcheck.setting
restore() {
    if [ -s "$state" ]; then
        settings put secure "$key" "$(cut -d= -f2 "$state")"
    else
        # Deleting the row alone can leave the previous weight active until reboot.
        settings put secure "$key" 0
        settings delete secure "$key" >/dev/null
    fi
    rm "$state"
}
# Recover a check interrupted after the write, before recording a new baseline.
[ ! -f "$state" ] || restore
settings list secure | grep "^$key=" > "$state" || :
trap restore EXIT
trap 'exit 1' HUP INT TERM
am force-stop "$pkg"
am start -W -n "$pkg/dev.mygo.MyGoActivity" >/dev/null
pid=$(pidof "$pkg")
log() { logcat -d --pid="$pid" -v raw -s mygo:I; }
wait_for() {
    end=$(($(date +%s) + 60))
    until "$@"; do [ "$(date +%s)" -lt "$end" ] || { echo "timed out: $*" >&2; exit 1; }; sleep .1; done
}
shown() { log | grep -q 'back-check: dialog true'; }
active() { log | grep -c 'back-check: active' || :; }
wait_for shown
n=$(active)
resumed() { [ "$(active)" -gt "$n" ]; }
value=300
case $(dumpsys activity activities | grep -m1 "mGlobalConfig=") in
    *fontWeightAdjustment=300\}*) value=100 ;;
esac
settings put secure "$key" "$value"
wait_for resumed
input keyevent KEYCODE_BACK
foreground() { dumpsys activity activities | grep -E 'topResumedActivity=|mResumedActivity:' | grep -qF "$pkg/"; }
closed() {
    foreground || { echo 'Back left the app' >&2; exit 1; }
    log | grep -q 'back-check: dialog false'
}
wait_for closed
echo 'Back closed the dialog and kept the app in front'
