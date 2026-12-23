#!/usr/bin/env python3
import os
import pty
import select
import shlex
import signal
import subprocess
import sys
import tempfile
import time


SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
COMMON_SH = os.path.join(SCRIPT_DIR, "common.sh")
USERNAME = "quantix_test_user"
SYS_PASSWORD = "SysPass123!"
APP_PASSWORD = "QuantixPass123!"


def clean_env():
    env = os.environ.copy()
    for key in ("IRIS_SYS_PASSWORD", "QUANTIX_IRIS_PASSWORD", "QUANTIX_IRIS_USERNAME"):
        env.pop(key, None)
    return env


def run_pty(command, inputs, prompts, env):
    pid, fd = pty.fork()
    if pid == 0:
        os.execve("/bin/bash", ["bash", "-c", command], env)

    output = bytearray()
    sent = 0
    status = None
    deadline = time.monotonic() + 10
    try:
        while time.monotonic() < deadline:
            ready, _, _ = select.select([fd], [], [], 0.1)
            if ready:
                try:
                    chunk = os.read(fd, 4096)
                except OSError:
                    _, status = os.waitpid(pid, 0)
                    break
                if not chunk:
                    _, status = os.waitpid(pid, 0)
                    break
                output.extend(chunk)
                decoded = output.decode(errors="replace")
                while sent < len(prompts) and prompts[sent] in decoded:
                    os.write(fd, inputs[sent])
                    sent += 1

            waited, child_status = os.waitpid(pid, os.WNOHANG)
            if waited:
                status = child_status
                break
        if status is None:
            try:
                os.kill(pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            _, status = os.waitpid(pid, 0)
            raise AssertionError(f"interactive credential prompt timed out after {sent} responses:\n{output.decode(errors='replace')}")
    finally:
        os.close(fd)

    return os.waitstatus_to_exitcode(status), output.decode(errors="replace"), sent


def run_command(command, env):
    return subprocess.run(
        ["bash", "-c", command],
        env=env,
        text=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        check=False,
    )


def check(condition, message):
    if not condition:
        raise AssertionError(message)


def test_interactive_prompts():
    command = f"source {shlex.quote(COMMON_SH)}; iris_defaults || exit $?; printf '\\nCREDENTIALS_OK:%s\\n' \"$QUANTIX_IRIS_USERNAME\""
    prompts = [
        "Quantix application username [quantix_app]: ",
        "New IRIS _SYSTEM password: ",
        "Confirm IRIS _SYSTEM password: ",
        "New Quantix application password: ",
        "Confirm Quantix application password: ",
    ]
    inputs = [
        f"{USERNAME}\n".encode(),
        f"{SYS_PASSWORD}\n".encode(),
        f"{SYS_PASSWORD}\n".encode(),
        f"{APP_PASSWORD}\n".encode(),
        f"{APP_PASSWORD}\n".encode(),
    ]
    code, output, sent = run_pty(command, inputs, prompts, clean_env())
    check(code == 0 and sent == len(prompts), f"interactive credential collection failed:\n{output}")
    check(f"CREDENTIALS_OK:{USERNAME}" in output, "interactive username was not applied")
    check(SYS_PASSWORD not in output and APP_PASSWORD not in output, "a hidden password was echoed")


def test_default_username():
    command = f"source {shlex.quote(COMMON_SH)}; iris_defaults || exit $?; printf '\\nCREDENTIALS_OK:%s\\n' \"$QUANTIX_IRIS_USERNAME\""
    prompts = [
        "Quantix application username [quantix_app]: ",
        "New IRIS _SYSTEM password: ",
        "Confirm IRIS _SYSTEM password: ",
        "New Quantix application password: ",
        "Confirm Quantix application password: ",
    ]
    inputs = [
        b"\n",
        f"{SYS_PASSWORD}\n".encode(),
        f"{SYS_PASSWORD}\n".encode(),
        f"{APP_PASSWORD}\n".encode(),
        f"{APP_PASSWORD}\n".encode(),
    ]
    code, output, sent = run_pty(command, inputs, prompts, clean_env())
    check(code == 0 and sent == len(prompts), f"default username prompt failed:\n{output}")
    check("CREDENTIALS_OK:quantix_app" in output, "blank username did not select quantix_app")


def test_password_mismatch():
    command = f"source {shlex.quote(COMMON_SH)}; iris_defaults"
    prompts = [
        "Quantix application username [quantix_app]: ",
        "New IRIS _SYSTEM password: ",
        "Confirm IRIS _SYSTEM password: ",
    ]
    inputs = [f"{USERNAME}\n".encode(), f"{SYS_PASSWORD}\n".encode(), b"NotTheSame123!\n"]
    code, output, sent = run_pty(command, inputs, prompts, clean_env())
    check(code != 0 and sent == len(prompts), "a mismatched password confirmation was accepted")
    check("passwords did not match" in output.lower(), "password mismatch was not explained")


def test_invalid_password_rejected():
    command = f"source {shlex.quote(COMMON_SH)}; iris_defaults || exit $?"
    prompts = [
        "Quantix application username [quantix_app]: ",
        "New IRIS _SYSTEM password: ",
    ]
    for invalid_password in ("short", "PasswordContains?", "A" * 33):
        inputs = [f"{USERNAME}\n".encode(), f"{invalid_password}\n".encode()]
        code, output, sent = run_pty(command, inputs, prompts, clean_env())
        check(code != 0 and sent == len(prompts), f"invalid password {invalid_password!r} was accepted")
        check("8-32 characters" in output, "invalid password requirements were not explained")


def test_noninteractive_credentials():
    command = f"source {shlex.quote(COMMON_SH)}; iris_defaults || exit $?; printf 'OVERRIDE_OK\\n'"
    env = clean_env()
    env.update(QUANTIX_IRIS_USERNAME=USERNAME, QUANTIX_IRIS_PASSWORD=APP_PASSWORD)
    result = run_command(command, env)
    check(result.returncode != 0, "missing noninteractive credentials were accepted")
    check("IRIS_SYS_PASSWORD" in result.stdout, "missing SYS password was not reported")

    env["IRIS_SYS_PASSWORD"] = SYS_PASSWORD
    result = run_command(command, env)
    check(result.returncode == 0 and "OVERRIDE_OK" in result.stdout, "environment overrides failed")
    check(SYS_PASSWORD not in result.stdout and APP_PASSWORD not in result.stdout, "an environment password was printed")

    env.pop("QUANTIX_IRIS_PASSWORD")
    result = run_command(command, env)
    check(result.returncode != 0 and "QUANTIX_IRIS_PASSWORD" in result.stdout, "missing app password was not reported")


def test_admin_username_rejected():
    command = f"source {shlex.quote(COMMON_SH)}; iris_defaults"
    env = clean_env()
    env.update(
        IRIS_SYS_PASSWORD=SYS_PASSWORD,
        QUANTIX_IRIS_USERNAME="SuperUser",
        QUANTIX_IRIS_PASSWORD=APP_PASSWORD,
    )
    result = run_command(command, env)
    check(result.returncode != 0 and "reserved" in result.stdout.lower(), "an administrator username was accepted")


def test_discovery_selection():
    command = f"""
source {shlex.quote(COMMON_SH)}
podman() {{
    case "$*" in
        'container exists quantix-iris-dev') return 1 ;;
        'ps --format {{{{.Names}}}}|{{{{.Image}}}}|{{{{.Ports}}}}')
            printf '%s\\n' \\
                'first-iris|docker.io/intersystems/iris-community:latest-cd|127.0.0.1:52773->52773/tcp' \\
                'second-iris|custom/iris:latest|127.0.0.1:52800->52773/tcp'
            ;;
        *) printf 'unexpected discovery command: %s\\n' "$*" >&2; return 2 ;;
    esac
}}
iris_resolve_dev_container 0 quantix-iris-dev || exit $?
printf '\\nSELECTED_CONTAINER:%s\\n' "$IRIS_CONTAINER"
"""
    code, output, sent = run_pty(command, [b"2\n"], ["Select an IRIS container by number: "], clean_env())
    check(code == 0 and sent == 1, f"interactive container selection failed:\n{output}")
    check("second-iris" in output and "52800->52773/tcp" in output, "candidate name or actual ports were not displayed")
    check("update its IRIS credentials" in output and "Development System" in output, "selection warning did not explain provisioning effects")
    check("SELECTED_CONTAINER:second-iris" in output, "the selected IRIS container was not returned")


def test_provisioning_payload():
    command = f"""
source {shlex.quote(COMMON_SH)}
podman() {{
    case "$*" in
        *quantix-iris-merge*) cat > "$CAPTURE_DIR/merge.conf" ;;
        *quantix-iris-user*) cat > "$CAPTURE_DIR/user.script" ;;
        *) printf 'unexpected provisioning command\\n' >&2; return 2 ;;
    esac
}}
iris_defaults || exit $?
provision_iris synthetic-iris
mv "$CAPTURE_DIR/merge.conf" "$CAPTURE_DIR/merge-default.conf"
provision_iris synthetic-iris DEVELOPMENT
mv "$CAPTURE_DIR/merge.conf" "$CAPTURE_DIR/merge-development.conf"
"""
    env = clean_env()
    with tempfile.TemporaryDirectory(prefix="quantix-iris-test-") as capture_dir:
        env.update(
            CAPTURE_DIR=capture_dir,
            IRIS_SYS_PASSWORD=SYS_PASSWORD,
            QUANTIX_IRIS_USERNAME=USERNAME,
            QUANTIX_IRIS_PASSWORD=APP_PASSWORD,
        )
        result = run_command(command, env)
        check(result.returncode == 0, f"provisioning payload capture failed:\n{result.stdout}")
        with open(os.path.join(capture_dir, "merge-default.conf"), encoding="utf-8") as file:
            default_merge_payload = file.read()
        with open(os.path.join(capture_dir, "merge-development.conf"), encoding="utf-8") as file:
            development_merge_payload = file.read()
        with open(os.path.join(capture_dir, "user.script"), encoding="utf-8") as file:
            user_payload = file.read()
        check("ModifyUser:Name=_SYSTEM" not in default_merge_payload, "SYS password still uses the unsupported CPF merge action")
        check("Password=" not in default_merge_payload, "a credential was included in the CPF merge")
        check(
            'AdminPriv="%DB_OBJECT_DEFINITION,%BUILD_INDEX"' in default_merge_payload,
            "the app role does not receive the SQL definition privileges",
        )
        check("%NOJOURN" not in default_merge_payload, "provisioning still requests the %NOJOURN privilege")
        check("[Startup]" not in default_merge_payload, "default provisioning unexpectedly changes System Mode")
        check("[Startup]\nSystemMode=DEVELOPMENT" in development_merge_payload, "development provisioning did not set Development System mode")
        check("Kill properties" in user_payload, "SYS password properties were not cleared before app-user provisioning")
        check('Set username="_SYSTEM"' in user_payload, "SYS account was not selected for password update")
        check(f'Set properties("Password")="{SYS_PASSWORD}"' in user_payload, "SYS password was not provisioned through the users API")
        check("Security.Users).Modify(username,.properties)" in user_payload, "SYS password does not use Security.Users.Modify")
        check(
            user_payload.index("Security.Users).Modify(username,.properties)") < user_payload.index("Kill properties"),
            "SYS password update did not complete before its properties were cleared",
        )
        check(f'Set username="{USERNAME}"' in user_payload, "application username was not provisioned")
        check(APP_PASSWORD in user_payload, "application password was not provisioned")
        check("Security.Users).Modify(username,.properties)" in user_payload, "existing application users are not updated")


def main():
    test_interactive_prompts()
    test_default_username()
    test_password_mismatch()
    test_invalid_password_rejected()
    test_noninteractive_credentials()
    test_admin_username_rejected()
    test_discovery_selection()
    test_provisioning_payload()
    print("IRIS credential regression tests passed.")


if __name__ == "__main__":
    try:
        main()
    except Exception as error:
        print(f"IRIS credential regression test failed: {error}", file=sys.stderr)
        raise