#!/system/bin/sh
ID=ksu-tailscale

if pm path io.github.a13e300.ksuwebui >/dev/null 2>&1; then
    echo "- Launching WebUI in KsuWebUIStandalone..."
    am start -n "io.github.a13e300.ksuwebui/.WebUIActivity" -e id "$ID"
elif pm path com.dergoogler.mmrl.wx >/dev/null 2>&1; then
    echo "- Launching WebUI in WebUI X..."
    am start -n "com.dergoogler.mmrl.wx/.ui.activity.webui.WebUIActivity" -e MOD_ID "$ID"
else
    echo "! Install KsuWebUIStandalone or WebUI X to open the WebUI"
    sleep 3
    am start -a android.intent.action.VIEW -d "https://github.com/KOWX712/KsuWebUIStandalone/releases"
    exit 1
fi
