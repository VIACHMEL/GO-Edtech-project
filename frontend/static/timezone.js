(() => {
    const script = document.currentScript;
    let device; try { device = Intl.DateTimeFormat().resolvedOptions().timeZone; } catch { return; }
    if (!device || !/^[A-Za-z0-9_+./-]{1,90}$/.test(device)) return;
    const value = encodeURIComponent(device), current=()=>document.cookie.split("; ").find(x=>x.startsWith("edtech_device_tz="))?.slice("edtech_device_tz=".length);
    if (current() === value) return;
    document.cookie="edtech_device_tz="+value+"; Max-Age=31536000; Path=/; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");
    if (current()===value && script.dataset.safe==="1" && !script.dataset.fixed && script.dataset.active!==device) location.replace(location.href);
})();