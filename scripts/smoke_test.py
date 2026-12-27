#!/usr/bin/env python3
"""Optional pseudo-terminal end-to-end test (requires Python and pexpect)."""
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import pexpect

binary = str(Path(sys.argv[1] if len(sys.argv)>1 else "bin/aliasforge-linux-amd64").resolve())
with tempfile.TemporaryDirectory(prefix="aliasforge-smoke-") as tmp:
    home = Path(tmp)
    (home / "Project space").mkdir()
    (home / "bin").mkdir()
    executable = home / "bin" / "afexample"
    executable.write_text("#!/bin/bash\necho example\n")
    executable.chmod(0o700)
    rc = home / ".bashrc"
    rc.write_text("# pre-existing startup\nalias existing='echo existing'\n")
    env = dict(os.environ, HOME=tmp, PATH=str(home / "bin")+":"+os.environ["PATH"], TERM="xterm-256color")
    def run(*args):
        return subprocess.check_output([binary,*args],env=env,text=True)
    child = pexpect.spawn(binary, env=env, encoding="utf-8", timeout=8, dimensions=(32,100))
    try:
        child.expect_exact("Choose: ")
        child.sendline("8")
        child.expect_exact("[y/N] ")
        child.sendline("y")
        child.expect_exact("Enabled Bash integration.")
        child.expect_exact("Choose: ")
        child.sendline("1")
        child.expect_exact("Alias name: ")
        child.sendline("afproject")
        child.expect_exact("Command: ")
        child.send("cd ~/Proj\t")
        child.sendline("")
        child.expect_exact("Preview: alias afproject='cd ~/Project\\ space/'")
        child.expect_exact("[y/N] ")
        child.sendline("y")
        child.expect_exact("Saved: alias afproject=")
        child.expect_exact("Choose: ")
        child.sendline("1")
        child.expect_exact("Alias name: ")
        child.sendline("afexec")
        child.expect_exact("Command: ")
        child.send("afexa\t")
        child.sendline("")
        child.expect_exact("Preview: alias afexec='afexample'")
        child.expect_exact("[y/N] ")
        child.sendline("y")
        child.expect_exact("Saved: alias afexec=")
        child.expect_exact("Choose: ")
        child.sendline("3")
        child.expect_exact("Alias to edit (Tab completes): ")
        child.send("afex\t")
        child.sendline("")
        child.expect_exact("Alias name: ")
        child.sendline("")
        child.expect_exact("Command: ")
        child.sendcontrol("u")
        child.sendline("echo edited")
        child.expect_exact("Preview: alias afexec='echo edited'")
        child.expect_exact("[y/N] ")
        child.sendline("y")
        child.expect_exact("Saved: alias afexec=")
        child.expect_exact("Choose: ")
        child.sendline("0")
        child.expect(pexpect.EOF)
        child.close()
        assert child.exitstatus == 0, child.exitstatus
    except Exception:
        print(child.before, file=sys.stderr)
        raise
    output = subprocess.check_output(
        ["bash","--noprofile","--norc","-O","expand_aliases","-c",
         'source "$HOME/.bashrc"\nexisting\nafexec\nafproject\npwd\n'],
        env=env,text=True)
    assert output.splitlines() == ["existing","edited",str(home / "Project space")], output
    snapshot = run("backup").strip().split("Backup saved: ",1)[1]
    run("delete","afexec")
    assert "afexec" not in run("list")
    run("restore",snapshot)
    assert "afexec" in run("list")
    run("disable")
    assert "existing" in rc.read_text() and "# >>> AliasForge >>>" not in rc.read_text()
    print("PASS: real terminal Tab completion, edit, startup integration, execution, backup, restore and disable.")
