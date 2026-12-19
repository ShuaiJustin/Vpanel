#!/usr/bin/env python3
"""Install a user LaunchAgent. A local age identity must already exist."""
import os
import plistlib
import shutil
import subprocess
from pathlib import Path

os.umask(0o077)
base = Path.home() / "Library/Application Support/VPanelBackup"
for name in ("identity.txt", "recipient.txt", "bin/age"):
    if not (base / name).is_file():
        raise SystemExit("Missing " + name)
if (base / "identity.txt").stat().st_mode & 0o077:
    raise SystemExit("Protect identity.txt with chmod 600")
script = base / "bin/pull"
shutil.copyfile(Path(__file__).with_name("pull-encrypted-backup.sh"), script)
script.chmod(0o700)
label = "local.vpanel.encrypted-backup"
job = Path.home() / "Library/LaunchAgents" / (label + ".plist")
job.parent.mkdir(parents=True, exist_ok=True)
spec = {
    "Label": label, "ProgramArguments": [str(script)],
    "StartCalendarInterval": [{"Hour": h, "Minute": 40} for h in (3, 9, 15, 21)],
    "StandardOutPath": str(base / "backup.log"), "StandardErrorPath": str(base / "backup.log"),
    "ProcessType": "Background", "LowPriorityIO": True, "RunAtLoad": True,
}
domain = "gui/" + str(os.getuid())
if job.exists():
    subprocess.run(["launchctl", "bootout", domain + "/" + label], check=False)
job.write_bytes(plistlib.dumps(spec))
subprocess.run(["launchctl", "bootstrap", domain, job], check=True)
