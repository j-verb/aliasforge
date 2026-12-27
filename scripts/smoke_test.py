#!/usr/bin/env python3
"""Optional pseudo-terminal end-to-end test (requires Python and pexpect)."""
import os
import re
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
    (home / "bin" / "aliasforge").symlink_to(binary)
    executable = home / "bin" / "afexample"
    executable.write_text("#!/bin/bash\necho example\n")
    executable.chmod(0o700)
    rc = home / ".bashrc"
    rc.write_text("# pre-existing startup\nalias existing='echo existing'\nPS1='AFTEST> '\n")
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
    # Open an actual interactive parent shell with the upgraded integration.
    # Verify a new alias can be immediately invoked after exiting the builder.
    shell = pexpect.spawn("bash", ["--noprofile", "--rcfile", str(rc), "-i"],
                          env=env, encoding="utf-8", timeout=10, dimensions=(32,100))
    try:
        shell.expect_exact("AFTEST> ")
        shell.sendline("aliasforge status")
        shell.expect_exact("Current shell sync: active")
        shell.expect_exact("AFTEST> ")
        shell.sendline("aliasforge")
        shell.expect_exact("Choose: ")
        assert "Live sync: active" in shell.before
        shell.sendline("1")
        shell.expect_exact("Alias name: ")
        shell.sendline("afhot")
        shell.expect_exact("Command: ")
        shell.sendline("echo instant")
        shell.expect_exact("[y/N] ")
        shell.sendline("y")
        shell.expect_exact("Saved: alias afhot=")
        shell.expect_exact("Saved and verified: afhot")
        shell.expect_exact("Choose: ")
        shell.sendline("0")
        shell.expect_exact("AFTEST> ")
        shell.sendline("afhot")
        shell.expect_exact("instant\r\n")
        shell.expect_exact("AFTEST> ")
        shell.sendline("aliasforge edit afhot 'echo refreshed'")
        shell.expect_exact("AFTEST> ")
        shell.sendline("afhot")
        shell.expect_exact("refreshed\r\n")
        shell.expect_exact("AFTEST> ")
        shell.sendline("aliasforge rename afhot afnew")
        shell.expect_exact("AFTEST> ")
        shell.sendline("if type afhot >/dev/null 2>&1; then echo stale; else echo cleared; fi")
        shell.expect_exact("\rcleared\r\n")
        shell.expect_exact("AFTEST> ")
        shell.sendline("afnew")
        shell.expect_exact("refreshed\r\n")
        shell.expect_exact("AFTEST> ")
        shell.sendline("aliasforge delete afnew")
        shell.expect_exact("AFTEST> ")
        shell.sendline("if type afnew >/dev/null 2>&1; then echo stale; else echo cleared; fi")
        shell.expect_exact("\rcleared\r\n")
        shell.expect_exact("AFTEST> ")
        shell.sendline("existing")
        shell.expect_exact("\rexisting\r\n")
        shell.expect_exact("AFTEST> ")
        shell.sendline("aliasforge add existing 'echo managed'")
        shell.expect_exact("AFTEST> ")
        shell.sendline("existing")
        shell.expect_exact("\rmanaged\r\n")
        shell.expect_exact("AFTEST> ")
        shell.sendline("aliasforge delete existing")
        shell.expect_exact("AFTEST> ")
        shell.sendline("existing")
        shell.expect_exact("\rexisting\r\n")
        shell.expect_exact("AFTEST> ")
        # Save an alias snapshot from the menu, delete a saved alias, then
        # navigate the actual backup picker and recover it without typing paths.
        shell.sendline("aliasforge")
        shell.expect_exact("Choose: ")
        shell.sendline("6")
        shell.expect_exact("Backup saved:")
        shell.expect_exact("Choose: ")
        shell.sendline("0")
        shell.expect_exact("AFTEST> ")
        shell.sendline("aliasforge delete afexec")
        shell.expect_exact("AFTEST> ")
        shell.sendline("if type afexec >/dev/null 2>&1; then echo stale; else echo cleared; fi")
        shell.expect_exact("\rcleared\r\n")
        shell.expect_exact("AFTEST> ")
        shell.sendline("aliasforge")
        shell.expect_exact("Choose: ")
        shell.sendline("7")
        shell.expect_exact("Backup number: ")
        assert "aliases-" in shell.before
        assert "2 aliases" in shell.before
        shell.sendline("1")
        shell.expect_exact("Selected:")
        shell.expect_exact("afexec")
        shell.expect_exact("[y/N] ")
        shell.sendline("y")
        shell.expect_exact("Restored and verified 2 aliases.")
        shell.expect_exact("Choose: ")
        shell.sendline("0")
        shell.expect_exact("AFTEST> ")
        shell.sendline("afexec")
        shell.expect_exact("\redited\r\n")
        shell.expect_exact("AFTEST> ")
        shell.sendline("aliasforge disable")
        shell.expect_exact("AFTEST> ")
        shell.sendline("if type afexec >/dev/null 2>&1; then echo stale; else echo cleared; fi")
        shell.expect_exact("\rcleared\r\n")
        shell.expect_exact("AFTEST> ")
        shell.sendline("exit")
        shell.expect(pexpect.EOF)
        shell.close()
        assert shell.exitstatus == 0, shell.exitstatus
    except Exception:
        print(shell.before, file=sys.stderr)
        raise
    snapshot = run("backup").strip().split("Backup saved: ",1)[1]
    run("delete","afexec")
    assert "afexec" not in run("list")
    run("restore",snapshot)
    assert "afexec" in run("list")
    run("disable")
    assert "existing" in rc.read_text() and "# >>> AliasForge >>>" not in rc.read_text()
    # Test both responsive layouts and the NO_COLOR accessibility preference
    # against the actual interactive program, not just the rendering helper.
    color_env = dict(env)
    color_env.pop("NO_COLOR", None)
    for width, colors in [(100, True), (52, True), (80, False)]:
        view_env = dict(color_env)
        if not colors:
            view_env["NO_COLOR"] = "1"
        view = pexpect.spawn(binary, env=view_env, encoding="utf-8", timeout=8,
                             dimensions=(40, width))
        try:
            view.expect_exact("Choose: ")
            shown = view.before
            has_style = bool(re.search(r"\x1b\[[0-9;]*m", shown))
            assert has_style == colors, (width, colors, shown)
            plain = re.sub(r"\x1b\[[0-9;]*m", "", shown)
            assert "managed aliases" in plain and "Bash hook: not enabled" in plain
            headings = [line for line in plain.splitlines() if "MANAGE ALIASES" in line]
            assert headings and ("TOOLS" in headings[0]) == (width >= 66)
            view.sendline("2")
            view.expect_exact("Choose: ")
            assert "NAME" in view.before and "COMMAND" in view.before and "afproject" in view.before
            view.sendline("q")
            view.expect(pexpect.EOF)
            view.close()
            assert view.exitstatus == 0, view.exitstatus
        finally:
            if view.isalive():
                view.close(force=True)
    print("PASS: Tab completion, verified saves, live alias activation, backup picker and restored alias execution, responsive UI and NO_COLOR.")
