# Monitor a VPS

[Tiếng Việt](vps.vi.md)

StatHop on Windows shows the CPU, RAM, disk, network speed and latency of your servers, on the PC and on the phone. An IP address alone is not enough. Two things have to be ready:

- **An SSH key.** StatHop signs in with the key on your PC and has no field for a password.
- **Prometheus and Node Exporter on the server.** Node Exporter measures the server, Prometheus keeps the numbers, and StatHop reads them through SSH.

| Step | Where | What |
| --- | --- | --- |
| [1](#1-give-the-server-your-ssh-key) | PowerShell on the PC | Give the server your SSH key |
| [2](#2-install-the-monitoring-tools) | The server | Install the monitoring tools |
| [3](#3-add-the-server-to-stathop) | StatHop | Add the server |

In every command, replace `USER` with your account on the server, often `root`, and `SERVER_IP` with its address. If SSH does not use port 22, write `ssh -p PORT` in place of `ssh`.

## 1. Give the server your SSH key

Open **PowerShell** on the PC and create a key. If you already have one, this command does nothing.

```powershell
if (!(Test-Path "$env:USERPROFILE\.ssh\id_ed25519.pub")) { ssh-keygen -t ed25519 }
```

Press Enter at every question. Leave the passphrase empty, because StatHop cannot type it. Whoever can use this key can sign in to your server, so keep the file on your PC. If you want a passphrase, add the key to `ssh-agent`.

Send the key to the server:

```powershell
type $env:USERPROFILE\.ssh\id_ed25519.pub | ssh USER@SERVER_IP "mkdir -p ~/.ssh && chmod 700 ~/.ssh && (echo; tr -d '\r') >> ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys"
```

The first time, SSH asks if you trust the server. Compare the fingerprint with the one in your provider's control panel, if it shows one. Type `yes`, then the password of the server.

Check that it works:

```powershell
ssh -o BatchMode=yes USER@SERVER_IP "echo OK"
```

You should see `OK` without a question. StatHop cannot connect before this works.

## 2. Install the monitoring tools

These steps are for **Ubuntu and Debian**. If the server already runs Prometheus, read [The server already has Prometheus](#the-server-already-has-prometheus) instead.

Sign in:

```powershell
ssh USER@SERVER_IP
```

Copy this whole block, paste it and press Enter:

```bash
(
set -e
if [ -e /etc/prometheus ] || sudo ss -ltn | grep -qE ':(9090|9100)\s'; then
  echo "Stopped: Prometheus, or a program on port 9090 or 9100, is already here."; exit 1
fi
sudo apt-get update
sudo mkdir -p /etc/prometheus
sudo tee /etc/prometheus/prometheus.yml >/dev/null <<'EOF'
global:
  scrape_interval: 15s
scrape_configs:
  - job_name: node-exporter
    static_configs:
      - targets: ['127.0.0.1:9100']
EOF
echo 'ARGS="--web.listen-address=127.0.0.1:9090"' | sudo tee /etc/default/prometheus >/dev/null
echo 'ARGS="--web.listen-address=127.0.0.1:9100"' | sudo tee /etc/default/prometheus-node-exporter >/dev/null
sudo env NEEDRESTART_MODE=l apt-get install -y --no-install-recommends \
  -o Dpkg::Options::=--force-confold prometheus prometheus-node-exporter
echo "Done. Wait one minute, then check."
)
```

The block stops without a change if it finds Prometheus or a program on port 9090 or 9100.

Wait one minute, then check:

```bash
promtool query instant http://127.0.0.1:9090 up
sudo ss -ltn | grep -E ':(9090|9100)'
```

- The first line should have `job="node-exporter"` and `=> 1`.
- Both ports should start with `127.0.0.1`, which means that only the server itself can open them. If you see `*:9090` or `0.0.0.0:9090`, run `sudo systemctl restart prometheus prometheus-node-exporter` and check again.

### Does this affect my other programs?

It adds two small services and does not change your apps, databases, containers or web server. It also tells Ubuntu not to restart other services during the installation. In our test on Ubuntu 24.04 the two services used about 66 MB of RAM right after the start. Keep about 200 MB of RAM and a few hundred MB of disk free. Prometheus deletes its data after 15 days.

On an important server, make a snapshot first.

## 3. Add the server to StatHop

1. Open **Data sources** and find **Remote VPS**.
2. Choose **Add VPS** first. The form may show a server that you saved before, and saving would then change that server.
3. Enter the **Host / IP** and the **User**. Leave **SSH port** empty if it is 22, and leave **Advanced options** alone.
4. Choose **Test connection**, then **Save and connect**.

![Add VPS form with a display name, an IP address and the user root](images/vps/form-en.png)

The server is ready when its status is **Online**:

![Server list with one server online, its CPU, RAM and ping](images/vps/connected-en.png)

StatHop reads the server every minute. Repeat the three steps for each new server. The key from step 1 can be used for all of them.

## If it does not connect

StatHop shows the reason under the form.

| Message | What to do |
| --- | --- |
| Install OpenSSH Client… | In Windows, open **Settings**, search for **Optional features** and add **OpenSSH Client** |
| Verify the server host key… | Run `ssh USER@SERVER_IP` once in PowerShell and type `yes`. If SSH warns that the key has **changed** and you did not reinstall the server, ask your provider first |
| SSH key rejected… | Check **User**, then repeat [step 1](#1-give-the-server-your-ssh-key) |
| OpenSSH rejected the private key permissions… | The key file on the PC can be read by other Windows accounts. Remove their access under **Properties → Security** |
| SSH connection failed… | Check the IP address, the SSH port, the firewall, and that the server is on |
| Check VPS Prometheus at 127.0.0.1:9090… | Do [step 2](#2-install-the-monitoring-tools). If it is done, check that SSH on the server allows `AllowTcpForwarding` |
| Check VPS Prometheus at **another address**… | You are probably editing another server. Choose **Add VPS**, or clear **Prometheus host** under **Advanced options** |
| Prometheus responded. Check that exactly one Node Exporter… | Wait one minute. Then check that the job is called `node-exporter`, and that it has only one server |

## The server already has Prometheus

StatHop can use it when:

- the job of Node Exporter is called `node-exporter`. Packages often call it `node`. Change `job_name` in `prometheus.yml` and restart Prometheus.
- this job measures exactly one server.
- the server can reach Prometheus itself at `127.0.0.1:9090`. For another address or port, fill in **Prometheus host** and **Prometheus port** under **Advanced options**.

If Prometheus runs in Docker, publish its port to the server only, with `127.0.0.1:9090:9090`. The address of a container, such as `172.18.0.3`, can change when the container starts again. Never open Prometheus to the internet, because it has no password by default.

## You can only sign in with a password

Make a tunnel in PowerShell, type the password and keep the window open:

```powershell
ssh -N -L 127.0.0.1:19090:127.0.0.1:9090 USER@SERVER_IP
```

In StatHop choose **Add VPS → Advanced options → Use forwarded port on PC** and enter `19090` under **PC port**. The numbers stop when you close the window.

## Remove the monitoring tools

```bash
sudo apt purge prometheus prometheus-node-exporter
```

This also deletes the collected numbers. In StatHop, choose **Edit** next to the server, then **Remove VPS**.
