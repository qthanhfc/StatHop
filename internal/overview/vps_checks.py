import json
import re
import socket
import ssl
import subprocess
import sys


def docker(*args):
    try:
        return subprocess.run(
            ["docker", *args], capture_output=True, text=True, timeout=2, check=False
        )
    except (OSError, subprocess.TimeoutExpired):
        return None


def check_containers(nginx, postgres, redis):
    result = docker("container", "ls", "-a", "--format", "{{.Names}} {{.State}}")
    if result is None or result.returncode != 0:
        return {}
    running = {line.rsplit(" ", 1)[0] for line in result.stdout.splitlines() if line.endswith(" running")}
    data = {"docker": 1, "containers": len(running)}
    if nginx != "-":
        data["nginx"] = int(nginx in running)
    if postgres != "-":
        if postgres not in running:
            data["postgres"] = 0
        else:
            ready = docker("exec", postgres, "sh", "-c",
                           'pg_isready -q -t 1 -U "${POSTGRES_USER:-postgres}" -d "${POSTGRES_DB:-postgres}"')
            if ready is not None and ready.returncode in (0, 1, 2):
                data["postgres"] = int(ready.returncode == 0)
    if redis != "-":
        if redis not in running:
            data["redis"] = 0
        else:
            data.update(check_redis(redis))
    return data


def check_redis(container):
    info = docker("exec", container, "sh", "-c",
                  'export REDISCLI_AUTH="${REDISCLI_AUTH:-${REDIS_PASSWORD:-}}"; '
                  'redis-cli --raw PING; redis-cli --raw INFO memory')
    if info is None:
        return {}
    lines = info.stdout.splitlines()
    if not lines or (lines[0] != "PONG" and not lines[0].startswith("NOAUTH ")):
        return {}
    data = {"redis": 1}
    memory = dict(line.split(":", 1) for line in lines[1:] if ":" in line)
    used, limit = memory.get("used_memory", ""), memory.get("maxmemory", "")
    if used.isdecimal() and limit.isdecimal() and int(limit) > 0:
        data["redisPercent"] = round(100 * int(used) / int(limit), 1)
    else:
        stats = docker("stats", "--no-stream", "--format", "{{.MemUsage}}", container)
        if stats is not None and stats.returncode == 0:
            reading = re.fullmatch(r"([0-9]+(?:\.[0-9]+)?)\s*(B|KiB|MiB|GiB|TiB)",
                                   stats.stdout.partition("/")[0].strip())
            if reading:
                value, unit = reading.groups()
                exponent = ("B", "KiB", "MiB", "GiB", "TiB").index(unit)
                data["redisMemory"] = round(float(value) * 1024 ** exponent)
    return data


def check_tls(host):
    try:
        context = ssl.create_default_context()
        with socket.create_connection(("127.0.0.1", 443), timeout=2) as connection:
            with context.wrap_socket(connection, server_hostname=host) as tls:
                return {"ssl": 1, "sslExpiry": ssl.cert_time_to_seconds(tls.getpeercert()["notAfter"])}
    except (OSError, ValueError):
        return {"ssl": 0}


nginx, postgres, redis, tls_host = sys.argv[1:]
metrics = check_containers(nginx, postgres, redis) if (nginx, postgres, redis) != ("-", "-", "-") else {}
if tls_host != "-":
    metrics.update(check_tls(tls_host))
print(json.dumps(metrics))
