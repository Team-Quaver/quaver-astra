#!/system/bin/sh
# On a dedicated device: install this app, then adb shell sh -s < check.sh.
set -eu
pkg=dev.mygo.test.urlcheck
url=mygocheck://one
key=font_weight_adjustment
state=/data/local/tmp/mygo-urlcheck.setting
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
[ ! -f "$state" ] || restore
settings list secure | grep "^$key=" > "$state" || :
trap restore EXIT
trap 'exit 1' HUP INT TERM
launch() { am start -W -a android.intent.action.VIEW -d "$url" -n "$pkg/dev.mygo.MyGoActivity" >/dev/null; }
am force-stop "$pkg"
launch
pid=$(pidof "$pkg")
log() { logcat -d --pid="$pid" -v raw -s mygo:I; }
wait_for() {
    end=$(($(date +%s) + 60))
    until "$@"; do [ "$(date +%s)" -lt "$end" ] || { echo "timed out: $*" >&2; exit 1; }; sleep .1; done
}
opened() { log | grep -qF "url-check: opened $1 $url"; }
active() { log | grep -c 'url-check: active' || :; }
wait_for opened 1
n=$(active)
resumed() { [ "$(active)" -gt "$n" ]; }
value=300
case $(dumpsys activity activities | grep -m1 "mGlobalConfig=") in
    *fontWeightAdjustment=300\}*) value=100 ;;
esac
settings put secure "$key" "$value"
wait_for resumed
# Resume follows delivery of the Activity's intent on the same event queue.
log | grep 'url-check: active' | tail -1 | grep -q 'active 1$' || { echo 'restoring the Activity delivered the old URL' >&2; exit 1; }
launch
wait_for opened 2
echo 'Restoring the Activity did not open the URL; sending it again did'
