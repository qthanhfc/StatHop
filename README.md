<p align="center">
  <img src="docs/images/logo.png" alt="StatHop" width="96">
</p>

<h1 align="center">StatHop</h1>

<p align="center">
  Turn your phone into a live dashboard, trackpad, scanner and file drop for your computer.<br>
  It runs over your own network and opens in the phone's browser.
</p>

<p align="center">
  <a href="https://stathop.cc">Website</a> ·
  <a href="https://github.com/qthanhfc/StatHop/releases/latest">Download</a> ·
  <a href="#get-started-on-windows">Get started</a> ·
  <a href="#every-screen">Screenshots</a> ·
  <a href="docs/advanced.md">Advanced setup</a>
</p>

![StatHop Overview on a phone in landscape, with a clock, weather, Pomodoro timer, AI usage limits, PC sensors and VPS status](docs/images/screens/phone-overview-landscape.png)

## What you can do

- **See your computer at a glance.** CPU, RAM, GPU, temperature, disk and network, next to the weather and a Pomodoro timer.
- **Keep your day in view.** Swipe right for a month calendar with your events, reminders, a 7-day forecast and countdowns. Open the next video meeting on the PC with one tap. Vietnamese lunar dates and holidays are optional.
- **Watch your AI limits.** Remaining 5-hour and weekly quota for Claude, Codex and Antigravity. You can add up to 12 more sources, such as OpenRouter.
- **Monitor servers.** CPU, RAM, disk, latency and service status for each VPS, read over SSH.
- **Follow coin prices (experimental).** Up to 5 coins with charts, on a page of their own and on the Board while no VPS has data.
- **Type from your phone.** Write, paste or dictate on the phone. The text lands at the cursor on your computer.
- **Send files both ways.** Photos and documents go from phone to PC or from PC to phone.
- **Scan paper into PDF.** StatHop finds the edges, straightens the page and recognizes the text.
- **Control Windows.** Use the phone as a trackpad, media remote and app launcher. View the PC screen and tap on it (experimental).
- **Shut down without surprises.** Before sleep or shutdown, the phone lists the scripts and apps that are still open and the ones that may have unsaved files. The PC can also wait for the scripts and shut down by itself afterwards.
- **Get alerts.** Windows notifications for a full disk, a hot CPU, a low AI quota or a stopped service.

The interface is in English by default. Vietnamese is also available in Settings, on the PC and on the phone.

### Platform support

| Feature | Windows 10/11 (x64) | macOS 13+ | Linux |
| --- | :---: | :---: | :---: |
| Type text from the phone | ✓ | ✓ | ✓ |
| Receive photos and documents | ✓ | ✓ | ✓ |
| Dashboard, alerts and data sources | ✓ | – | – |
| Send files to the phone | ✓ | – | – |
| Trackpad, media and app launch | ✓ | – | – |
| Ad blocking | ✓ | – | – |

The phone needs Safari with iOS 15.4 or later (iPhone 6s and newer), or a current browser on Android. You do not need to install an app on it.

## Get started on Windows

> [!NOTE]
> StatHop is the new name of SyncVoice. Versions up to v0.8.3 have the old name and an earlier interface. They cannot find the new versions by themselves, so [upgrade once by hand](#upgrade-from-syncvoice).

1. Open the [latest release](https://github.com/qthanhfc/StatHop/releases/latest) and download the file that ends in `windows-x64.zip`. Right-click it, choose **Extract All** and open the extracted folder.
2. Double-click **StatHop.exe**. StatHop has no digital signature, so Windows may show **Windows protected your PC**. If you downloaded it from the page above, choose **More info → Run anyway**.
3. Connect the phone and the computer to the same Wi-Fi or router. If Windows asks about network access, allow **Private networks**.
4. StatHop opens on the **Devices** page with a QR code. Open the phone's camera, point it at the code and tap the link.

![Devices page with paired phones and the QR code for pairing another one](docs/images/screens/pc-devices.png)

Each QR code works once and expires after two minutes. Choose **New code** to create another one.

For an extra check, turn on **Settings → Confirm a 6-digit code when pairing**. After the scan, the phone asks for a code that only the PC shows.

**Lending access to someone else?** Choose **Files only** above the QR code. That phone can send and receive files, but it cannot type, control the PC or see your Overview, and it is not remembered.

### Open it again later

StatHop remembers a phone paired with full access. Bookmark the page in your phone's browser and open the bookmark when both devices are on the same network.

<details>
<summary>Use a Home Screen icon on iPhone</summary>

A Home Screen app does not share its pairing data with Safari, so it has to be paired once on its own.

1. Add StatHop to the Home Screen from Safari, then open it from the new icon.
2. On the PC, create a new QR code.
3. Point the iPhone camera at the code and **copy the link without opening it**.
4. Paste it into **Pairing link** in the Home Screen app and tap **Connect**.

If the app reports a different address, open the current QR code in Safari, add the icon again and pair it with another new code.

</details>

### Upgrade from SyncVoice

1. Right-click the SyncVoice icon near the clock and choose **Quit**. The new version does not start while the old one is running.
2. Extract the new ZIP to its own folder and open **StatHop.exe**.

Settings and remembered phones come along. New files go to **Pictures → StatHop**; the ones you received earlier stay in **Pictures → SyncVoice**.

Versions up to 1.0 kept their settings in `%APPDATA%\SyncVoice`. StatHop copies them to `%APPDATA%\StatHop` once and leaves the old folder alone, so that you can still go back. Delete it when you no longer need the old version. On macOS, allow Accessibility once more, because the app has a new identifier.

### Update StatHop

StatHop looks for a new version when it opens and once a day after that. On Windows, a card then appears at the bottom of the sidebar. Choose **Update now** there or in **Settings**. StatHop downloads the new version, checks that it comes from the StatHop maintainer, closes and opens again. If the new version does not start, the old one comes back by itself. Nothing is installed until you choose the button.

- If StatHop cannot write to its own folder, choose **Download update** and replace **StatHop.exe** yourself.
- On macOS and Linux, download the new version yourself.
- Choose **Settings → Release channel → Beta** to get test versions too.

## Dashboard

Once paired, the phone opens the Overview, which it calls **Board**. Turn it sideways for the full three-column layout. StatHop asks the browser to keep the screen on while the page is visible.

Swipe left for **Control**, right for the **Calendar**, and right once more for the **Market**. The four pages form a ring, so you can keep swiping the same way. On Control, swipe outside the trackpad. The four dots at the bottom show where you are. If you switch prices off, the Market page and its dot go away.

### Plan your day

The month is always there. Connect a calendar under **Data sources** to add your events.

![Calendar page in landscape with the month, the next meeting, today's events and countdowns](docs/images/screens/phone-calendar-landscape.png)

- Tap a day to see its events and reminders, with the weather for the next seven days.
- Tap **+** to add a reminder or a countdown. StatHop saves them on the PC and does not write to your Google, Outlook or iCloud calendar.
- When an event has a Google Meet, Zoom, Microsoft Teams, Webex, Whereby or Jitsi link, **Open on PC** starts the meeting on the computer.
- Notifications appear 10 minutes before an event. Tap the event to choose another time or none.
- Vietnamese lunar dates and holidays follow your language and time zone. Change this under **Settings → Vietnamese lunar dates and holidays**.

### Follow coin prices (experimental)

![Board in landscape with four coins in the place of the VPS card](docs/images/screens/phone-overview-market.png)

- Prices take the place of the VPS card while no VPS is set up or every VPS has lost its connection. The card says when a VPS is disconnected. To always show one of them, select the VPS widget under **Screen layout** and change **This slot shows**.
- Tap the card, or swipe right from the calendar, for all symbols. Tap one for its chart over a day, a week, a month or a year.
- **Add symbol** finds any coin that Binance trades against USDT. The list holds up to 5 coins. The Board shows the first four symbols of the list.
- The same list is on the PC under **Data sources → Market**, with the order, the colors for up and down, and a switch that turns prices off.
- Prices come from Binance's public data and need no account or key. They can be late or wrong. StatHop only shows them; it cannot trade and gives no investment advice.

<table>
  <tr>
    <td><img src="docs/images/screens/phone-market.png" width="280" alt="Market page with five coins, their prices, changes and charts"></td>
    <td><img src="docs/images/screens/phone-market-detail.png" width="280" alt="Details of one coin with a chart over a month and its high, low and volume"></td>
  </tr>
  <tr>
    <td align="center"><b>All coins</b></td>
    <td align="center"><b>One coin</b></td>
  </tr>
</table>

![Market section on the PC with the list of coins, their order and the colors for up and down](docs/images/screens/pc-market.png)

### Arrange the screen

Open **Screen layout** on the PC. Drag widgets to move them, pull a corner to resize them, and hide the ones you do not need. **Preview** shows the result on different phone sizes. **Apply to phone** sends it to a paired device. Work, Evening and Weekend profiles each keep their own layout.

![Screen layout editor with the widget library, a phone canvas and options for the AI usage widget](docs/images/screens/pc-layout.png)

Choose the background, accent color, number font, corner radius and density under **Settings → Phone appearance**. The same page sets the clock's time zone, 12 or 24 hours, and °C or °F.

### Connect your data

**Data sources** shows what StatHop is reading and lets you check each source.

![Data sources page with AI services, computer sensors, two VPS servers, the market, weather, calendar, music and GitHub CI](docs/images/screens/pc-data-sources.png)

| Source | What it needs |
| --- | --- |
| Claude, Codex, Antigravity | The app or command-line tool, signed in on this PC |
| More AI services | An OpenRouter API key, a JSON API or a local JSON file |
| GPU, temperature and fan | A supported AMD driver or [LibreHardwareMonitor](https://github.com/LibreHardwareMonitor/LibreHardwareMonitor) |
| VPS | SSH access with an existing key, and Prometheus with Node Exporter on the server |
| Calendar | A private iCalendar link or an `.ics` file from Google Calendar, Outlook or iCloud. StatHop only reads it. |
| GitHub CI | The repository name, such as `owner/repo`. Runs appear on the PC. |
| Weather and clock | Your location. The default is Hanoi, so choose yours under **Weather → Choose location**. |

The board shows the tokens of the current 5-hour session, of today and of the week since Monday, and the requests of the week. StatHop adds them up from the session files of Claude Code, Claude Desktop and Codex on this PC, and only takes the counts. Claude Desktop often runs its sessions in the cloud. Use in the cloud, on the web, on other devices or inside WSL leaves no counts here. The board then says **Not run on this PC**, while the limits still include that use. Codex may also report totals of the account. Antigravity only reports its limits.

### Set up alerts

Create rules under **Alerts & automation** and choose how long a condition must last before Windows notifies you. Quiet hours keep the history without showing notifications. Alerts work while StatHop is running, including in the tray.

![Alerts page with five rules, their history and quiet hours](docs/images/screens/pc-alerts.png)

## Phone tools

<table>
  <tr>
    <td width="25%"><img src="docs/images/screens/phone-text.png" alt="Text tab with a draft and the Send button"></td>
    <td width="25%"><img src="docs/images/screens/phone-files.png" alt="Files tab with two selected photos and two files from the PC"></td>
    <td width="25%"><img src="docs/images/screens/phone-scan.png" alt="OCR tab with a straightened page and its recognized text"></td>
    <td width="25%"><img src="docs/images/screens/phone-control.png" alt="Control tab with a trackpad, media controls and app shortcuts"></td>
  </tr>
  <tr>
    <td align="center"><b>Text</b></td>
    <td align="center"><b>Files</b></td>
    <td align="center"><b>OCR</b></td>
    <td align="center"><b>Control</b></td>
  </tr>
</table>

### Text

1. On the computer, click where the text should go.
2. On the phone, open **Text** and type, paste or dictate.
3. Check the draft and tap **Send**.

On Windows you can also send the text to the clipboard or save it in the inbox. To translate a draft before sending, connect a local [LibreTranslate server](docs/advanced.md#translate-before-typing).

### Files

**Phone to PC.** Open **Files**, choose photos or documents and tap **Send to computer**. Files go to **Pictures → StatHop**, unless you choose another folder. On Windows, tap the destination to attach a file to a Codex draft or fill in an open file picker instead.

**PC to phone.** Drop files on **Inbox & sharing**, or choose **Choose files**. They appear under **Files from PC** on the phone, ready to download.

![Inbox and sharing page with sent and received files and the details of a PDF](docs/images/screens/pc-inbox.png)

| Limit | Value |
| --- | --- |
| Photos from the phone | JPEG or PNG, up to 20 MiB each |
| Documents from the phone | PDF, DOCX, XLSX, PPTX, CSV, TXT or Markdown, up to 50 MiB each |
| Files to the phone | Up to 20 at a time, 50 MiB each |

### Scan and OCR

Open **OCR** and take a photo of each page, or import pictures with **+**. Check the edges, then choose **Create PDF** or **Recognize text**. The recognition model is built for Vietnamese and also reads English text. You can edit the result before you copy or send it.

### Control

Drag to move the pointer, tap to click, and use two fingers to scroll or right-click. The same tab has media controls, app shortcuts and buttons to lock, mute, capture, sleep or shut down the PC.

<table>
  <tr>
    <td><img src="docs/images/screens/phone-shutdown.png" width="280" alt="Question before a shutdown with two running scripts, one of them chosen to wait for, four open apps and the buttons to shut down later or now"></td>
    <td valign="top">
      <b>Before sleep and shutdown</b>, the phone lists the scripts and apps that are open on the PC, how long each script has been running, and apps whose window shows an unsaved file.<br><br>
      <b>Shut down when finished</b> waits for the scripts you keep selected, and for scripts that start later. Clear the ones that never end, such as a test server. When all have ended, a countdown of 60 seconds starts. You can cancel at any time on the phone or in the StatHop window. The PC does not go to sleep by itself while it waits. Quitting StatHop cancels the plan.<br><br>
      A shutdown closes everything without asking to save, also when it comes later. A script that stops with an error counts as finished. Choose <b>Only lock</b> to keep it all running. After a lock, the phone says what goes on running.<br><br>
      StatHop shows only names, never window titles or whole command lines. Windows background services are not listed, and not every app reports unsaved files.
    </td>
  </tr>
</table>

**Mute mic** silences every microphone of the PC at once, whichever one your meeting uses. The button is red while they are muted. **Unmute mic** turns on again only those that StatHop muted. The meeting app itself may still show its own microphone button as on.

Choose what the phone may do under **Remote control** on the PC.

### View the screen (experimental)

See the Windows screen on the phone, tap where you want to click, and type with the phone's keyboard.

1. On the PC, open **Remote control** and switch on **View screen**. It is off by default.
2. On the phone, open the **Screen** tab and tap **Start viewing**.
3. Choose **Allow** or **View only** on the PC. Tick **Don't ask again** for a phone you trust. The view then starts as soon as you open the tab.

![The PC screen on the phone with touch and trackpad modes, keyboard, zoom and monitor buttons](docs/images/screens/phone-screen-landscape.png)

| On the picture | What happens on the PC |
| --- | --- |
| Tap, double-tap | Click, double-click |
| Hold | Right-click |
| Drag | Scroll, or move the picture while zoomed in |
| Tap, then drag | Drag an item or select text |
| Drag with two fingers | Scroll |
| Pinch | Zoom on the phone only |

Choose **Keyboard** to type. The row above the phone's keyboard has Esc, Tab, Ctrl, Alt, Shift, Win and the arrows. **More** adds F1 to F12, Home, End, Page Up, Page Down and shortcuts such as Alt+Tab.

If the Wi-Fi drops or you switch to another app, the view continues by itself for up to 2 minutes without asking again on the PC. Stopping it on either side ends it at once. On a slow connection, the automatic picture quality lowers the detail and raises it again later.

A blue border and a bar with **Stop** stay on the PC screen while a phone is viewing. The view ends by itself after 5 minutes without a touch, which you can change. The phone cannot see or use the Windows lock screen, administrator prompts or programs that run as administrator. It tells you when a window ignores your taps for that reason. There is no sound, and games or videos will not look smooth.

![Remote control page with phone permissions, screen viewing, app shortcuts, system actions, trackpad and safety settings](docs/images/screens/pc-remote-control.png)

**Phone microphone (experimental).** The companion app can stream the phone's microphone to Windows. It needs [VB-CABLE](https://vb-audio.com/Cable/) on the PC and a companion app that you build from [`mobile`](https://github.com/qthanhfc/StatHop/tree/main/mobile).

## Block ads on Windows

StatHop includes a DNS filter for known advertising domains. **It is off by default**, because it changes the DNS settings of the PC.

Go to **Settings → Ad filtering → DNS ad blocking** to turn it on. Windows asks for permission to change DNS. From then on the filter starts together with StatHop. In the same place you can pause it for 15 minutes, allow specific domains or turn it off, which restores your previous DNS settings.

From the same section you can also:

- **Share the filter over Wi-Fi** so a phone on the same private network can use it. Set the phone's DNS back to automatic before you stop sharing, quit StatHop or put the PC to sleep, or the phone may lose internet access.
- **Install the YouTube extension for Chrome**, which hides sponsored items and skips ads when YouTube allows it.

DNS filtering cannot remove ads served from the same domain as the content, including many YouTube ads.

## Privacy and security

- Phones connect directly to your computer over the local network. Text and files do not pass through a StatHop server.
- **The default QR code uses HTTP.** Use it only on a private network you trust. If you have a certificate and hostname that your phone trusts, you can set up HTTPS under **Settings → Session duration and HTTPS**.
- **The PC screen is encrypted on its way to the phone**, also over HTTP, together with your taps and typing. A remembered phone signs its request, so someone who only listens on the network cannot open the view. HTTP does not protect the StatHop page itself from someone who can change traffic on your network. Use HTTPS if that is a concern.
- Never share a pairing link. It gives access to your computer until it is used or expires.
- You can change a phone's permissions, disconnect it, or use **Revoke all devices** to remove every phone at once.
- **Hide personal details on the phone** keeps the PC name, AI plans, email addresses and the titles of events and reminders off the phone.
- **Lock the window when you are away** asks for Windows Hello, a PIN or your Windows password before StatHop opens again. It hides the window from people at your desk. It does not protect files in your Windows account.
- Reminders and countdowns that you add on the phone are saved on the PC. Notifications appear on the PC, and on the phone while StatHop is open there.
- StatHop backs up its settings and reminders every day and keeps 14 copies on the PC. They contain no keys, passwords or paired phones.
- The activity log stays on the PC. It does not contain text, file names, links or pairing codes.
- Some features contact outside services: weather (Open-Meteo), coin prices (Binance, only while someone looks at them; it receives the symbols you follow), update checks and downloads (GitHub), the websites you add as shortcuts (to get their icon), and any AI, calendar or CI source you connect. Your phone's keyboard may use the internet for dictation.

![Settings page with general, phone appearance, security, backup, file, ad filtering and update options](docs/images/screens/pc-settings.png)

## macOS and Linux

Download the archive for your computer from the [latest release](https://github.com/qthanhfc/StatHop/releases/latest). The control panel opens in your desktop browser and shows the pairing QR code.

- **macOS:** choose Apple Silicon or Intel and open the app. If macOS blocks it because it is not notarized, choose **System Settings → Privacy & Security → Open Anyway**. Grant Accessibility access when you choose **Allow typing**. [How to allow Accessibility access](https://support.apple.com/guide/mac-help/allow-accessibility-apps-to-access-your-mac-mh43185/mac)
- **Linux:** install `xdotool` on X11 or `wtype` on Wayland. [Linux desktop setup](docs/advanced.md#linux-desktop-setup)

## Troubleshooting

| Problem | What to try |
| --- | --- |
| The page opens but no button works | The browser is too old. iPhone 6, 6 Plus and older stop at iOS 12 and cannot run StatHop. Update iOS on a newer iPhone, or update Chrome on Android. |
| StatHop shows no QR code | The PC needs an address in a local network. A VPS or rented server usually has only an internet address, so StatHop cannot pair there. If StatHop says that port 47745 is in use, quit StatHop in the other Windows session. |
| The phone cannot open the page | Check that StatHop is running and both devices are on the same network. Guest Wi-Fi often blocks devices from reaching each other. |
| The bookmark no longer connects | Open **Settings → Remembered phones** and switch the QR address to IP. Scan a new code and replace the bookmark. |
| The window only says that StatHop couldn't open | Install the [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/), then quit StatHop from the tray and open it again. |
| StatHop closes by itself | [Report it](https://github.com/qthanhfc/StatHop/issues) with your Windows version and the end of `%APPDATA%\StatHop\logs\stathop-crash.log`. |
| Text does not appear | Click the destination field again, release any held keys and tap **Retry**. |
| A file is missing from a chat draft | Right-click the tray icon and choose **Show most recent file in Explorer**, then attach it yourself. |
| **Recognize text** fails on the phone | Try again closer to the Wi-Fi router: the first use loads about 3 MB from the PC. In Lockdown Mode, turn it off for this page. If it still fails, [report](https://github.com/qthanhfc/StatHop/issues) the words in brackets. |
| An HEIC photo cannot be sent | Export it as JPG, or import it in **OCR** to make a PDF. |
| A website stopped working | Pause the ad filter for 15 minutes. If that helps, add the site to the allowlist. |

## Build from source

You need Git, Go 1.26 or later and, on Windows, PowerShell 7.4 or later.

```powershell
git clone https://github.com/qthanhfc/StatHop.git
cd StatHop
pwsh -File scripts/build.ps1 -Version v1.0.0-dev
```

The script writes `dist/v1.0.0-dev/StatHop.exe` and a ZIP with its checksum.

On macOS or Linux:

```sh
CGO_ENABLED=0 go build -trimpath -o stathop ./cmd/stathop
./stathop
```

[More build options, the Android companion and tests](docs/advanced.md#build-from-source)

## Every screen

All screenshots use sample data.

<details>
<summary>Computer</summary>

**Setup guide, under Settings → Run setup again**

![Three-step setup with a QR code for pairing the first phone](docs/images/screens/pc-setup.png)

**Phone preview**

![Preview of the phone Overview inside the Screen layout page](docs/images/screens/pc-phone-preview.png)

The other pages appear above: [Screen layout](docs/images/screens/pc-layout.png), [Data sources](docs/images/screens/pc-data-sources.png), [Alerts & automation](docs/images/screens/pc-alerts.png), [Remote control](docs/images/screens/pc-remote-control.png), [Inbox & sharing](docs/images/screens/pc-inbox.png), [Devices](docs/images/screens/pc-devices.png) and [Settings](docs/images/screens/pc-settings.png).

</details>

<details>
<summary>Phone</summary>

<table>
  <tr>
    <td width="25%"><img src="docs/images/screens/phone-pair.png" alt="Pairing instructions"></td>
    <td width="25%"><img src="docs/images/screens/phone-overview.png" alt="Overview in portrait"></td>
    <td width="25%"><img src="docs/images/screens/phone-calendar.png" alt="Calendar page with the month, the next meeting, today's events and reminders"></td>
    <td width="25%"><img src="docs/images/screens/phone-settings.png" alt="Phone settings"></td>
  </tr>
  <tr>
    <td align="center">Pairing</td>
    <td align="center">Overview</td>
    <td align="center">Calendar</td>
    <td align="center">Settings</td>
  </tr>
</table>

![Market page in landscape with five coins](docs/images/screens/phone-market-landscape.png)

![Control tab in landscape with the trackpad, media controls and shortcuts](docs/images/screens/phone-control-landscape.png)

</details>

## License

StatHop is available under the [MIT License](LICENSE).
