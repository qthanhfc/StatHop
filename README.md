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
- **Follow the market (experimental).** Up to 5 coins with charts, or with Pro up to 30 symbols with Vietnamese indices and stocks, US stocks and funds, on a page of their own and on the Board while no VPS has data.
- **Type from your phone.** Write, paste or dictate on the phone. The text lands at the cursor on your computer.
- **Send files both ways.** Photos and documents go from phone to PC or from PC to phone.
- **Scan paper into PDF.** StatHop finds the edges, straightens the page and recognizes the text.
- **Control the computer.** Use the phone as a trackpad, media remote and app launcher. View the PC screen and tap on it (experimental).
- **Control OBS Studio (experimental).** Switch scenes, set volumes, show or hide sources, record and go live from the phone. A strip on every page warns you when the stream is in trouble.
- **Shut down without surprises.** Before sleep or shutdown, the phone lists the scripts and apps that are still open and the ones that may have unsaved files. The PC can also wait for the scripts and shut down by itself afterwards.
- **Control the PC from another network (Pro).** On 4G or in another Wi-Fi, the phone still opens your PC: its screen, trackpad, text, files and AI questions.
- **Approve AI tools (Pro, experimental).** When Claude Code, Codex and other tools ask before a command, read it on the phone and allow or deny it.
- **Use several computers (Pro, experimental).** Link them once, then move the same phone between them and see all of them on one page.
- **Get alerts.** Notifications on the computer for a full disk, a hot CPU, a low AI quota or a stopped service.

The interface is in English by default. Vietnamese is also available in Settings, on the PC and on the phone.

### Platform support

StatHop has the same pages and features on Windows, macOS and Linux. **The versions for macOS and Linux are experimental.** These parts differ:

| Feature | Windows 10/11 (x64) | macOS 13+ (experimental) | Linux with X11, or Wayland with GNOME (experimental) |
| --- | --- | --- | --- |
| StatHop itself | A window and an icon in the tray | A page in your browser, icons in the Dock and the menu bar | A page in your browser, an icon in the panel |
| Type, trackpad, view the screen | ✓ | After you allow it in System Settings | ✓ On Wayland the desktop asks once |
| What plays now | Every player | Music and Spotify | Every player with MPRIS |
| Temperatures | ✓ | – | When the kernel reports them |
| Change text that you just sent | ✓ | ✓ | In programs with accessibility |
| Phone microphone | With VB-CABLE | With BlackHole | ✓ |
| Attach a file in an open file picker | ✓ | – | – |

On macOS and Linux, the automatic tests pass, but other networks, several computers and AI approval have not been tried there yet. On a Mac this also applies to music and the phone microphone. On Linux with Wayland, KDE has not been tried and Sway cannot share its screen this way. Please [report](https://github.com/qthanhfc/StatHop/issues) what does not work.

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

**The phone cannot scan?** Type the address below the QR code, such as `192.168.1.12:47745`, into the browser on the phone and enter the 6-digit code shown with it. If the browser opens a search or an error, put `http://` in front of the address. The code ends together with the QR code. After 5 wrong tries it stops working until you create a new one.

For an extra check, turn on **Settings → Confirm a 6-digit code when pairing**. After the scan, the phone asks for a code that only the PC shows.

**Pairing a phone that needs less?** Choose what it may do above the QR code:

| Access | What the phone can do |
| --- | --- |
| **Full access** | Everything: typing, control, Overview and files. |
| **Overview only** | See the Overview, the calendar and coin prices, and change the calendar and the coin list. |
| **Trackpad & music** | Move the pointer and control music. Viewing the screen asks on the PC first. |
| **Files only** | Send and receive files. For someone else's phone: StatHop does not remember it. |

You can change the access of a paired phone or disconnect it at any time on the PC.

### Open it again later

StatHop remembers a paired phone, except one with **Files only**. Bookmark the page in your phone's browser and open the bookmark when both devices are on the same network.

The QR code opens the computer's IP address, so it works on every phone. iPhones and most phones with Android 12 or later then move to the computer's `.local` name, and their bookmark keeps working when the router gives the computer another IP address. Other phones stay on the IP address. If their bookmark stops opening, scan a new QR code.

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

StatHop looks for a new version when it opens and once a day after that. A card then appears at the bottom of the sidebar. Choose **Update now** there or in **Settings**. StatHop downloads the new version, checks that it comes from the StatHop maintainer, closes and opens again. If the new version does not start, the old one comes back by itself. Nothing is installed until you choose the button.

- If StatHop cannot write to its own folder, choose **Download update** and replace the program yourself.
- StatHop 1.0 for macOS and Linux could not update itself yet. Download the new version once.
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

### Follow stocks and coins (experimental)

![Market page in landscape with Vietnamese indices and stocks and US symbols, each with its price, change and chart](docs/images/screens/phone-market-landscape.png)

- Prices take the place of the VPS card while no VPS is set up or every VPS has lost its connection. The card says when a VPS is disconnected. To always show one of them, select the VPS widget under **Screen layout** and change **This slot shows**.
- Tap the card, or swipe right from the calendar, for all symbols. Tap one for its chart over a day, a week, a month or a year.
- **Add symbol** searches Vietnam, the US and coins by symbol or name. The Board shows the first four symbols of the list.
- Every market shows when it opens or closes. Holidays are known for both stock markets.
- The same list is on the PC under **Data sources → Market**, with the order, the colors for up and down, and a switch that turns prices off.
- Coins come from Binance's public data and need no account or key.
- Vietnamese indices and stocks need a key from the broker [DNSE](https://www.dnse.com.vn/). US stocks and funds need a free key from [Alpaca](https://alpaca.markets/); a Paper practice account is enough. Select **Add key** under **Data sources → Market**, where each step is explained. Indices of other countries can be followed through funds such as SPY, EWJ or VGK.
- StatHop checks a key before it saves it. Windows encrypts it for your account, it never goes to a phone, and an exported configuration does not contain it.
- During US trading hours the price is the one of the exchange IEX, which can differ a little from other exchanges. Vietnamese stocks are shown in thousands of dong.
- Prices can be late or wrong. StatHop only shows them; it cannot trade and gives no investment advice.

<table>
  <tr>
    <td width="33%"><img src="docs/images/screens/phone-market.png" alt="Market page with groups for indices, Vietnamese stocks and US stocks and the hours of each market"></td>
    <td width="33%"><img src="docs/images/screens/phone-market-detail.png" alt="Details of one symbol with a chart over a month and its high, low and volume"></td>
    <td width="33%"><img src="docs/images/screens/phone-market-add.png" alt="Search for a symbol in Vietnam, the US and coins"></td>
  </tr>
  <tr>
    <td align="center"><b>All symbols</b></td>
    <td align="center"><b>One symbol</b></td>
    <td align="center"><b>Add symbol</b></td>
  </tr>
</table>

**On the Board without a VPS**

![Board in landscape with the first four symbols in the place of the VPS card](docs/images/screens/phone-overview-market.png)

**On the PC, under Data sources → Market**

![Market section on the PC with three price sources, their keys and hours, and the list of symbols](docs/images/screens/pc-market.png)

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
| VPS | SSH access with an existing key, and Prometheus with Node Exporter on the server. [Step-by-step guide](docs/vps.md) · [Tiếng Việt](docs/vps.vi.md) |
| Calendar | A private iCalendar link or an `.ics` file from Google Calendar, Outlook or iCloud. StatHop only reads it. |
| GitHub CI | The repository name, such as `owner/repo`. Runs appear on the PC. |
| Market | Nothing for coins. A DNSE key for Vietnamese stocks and an Alpaca key for US stocks. |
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

**Dictate with one tap.** Tap **Dictate**, speak, and tap **Send**. Browsers open the microphone only on an HTTPS page, so this works at pc.stathop.cc and with [your own certificate](#privacy-and-security), but not on the default HTTP page. The first time, StatHop asks before the browser sends your voice to the service of its maker. On an iPhone, a [shortcut](docs/advanced.md#dictate-with-an-iphone-shortcut) also works at home over HTTP, without opening the page.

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

**Phone microphone (experimental).** The companion app can stream the phone's microphone to the computer. It needs [VB-CABLE](https://vb-audio.com/Cable/) on Windows or [BlackHole 2ch](https://existential.audio/blackhole/) on a Mac, and a companion app that you build from [`mobile`](https://github.com/qthanhfc/StatHop/tree/main/mobile).

### Control OBS Studio (experimental)

You need OBS Studio 28 or later, on the same computer or on [another PC in the same network](#obs-on-another-pc).

1. On the PC, open **Remote control → Control OBS** and select **Connect OBS**. If the server of OBS is still off, the card shows the three steps to switch it on.
2. Under **Phones that may control OBS**, switch on your phone. Other phones cannot see or change anything in OBS.
3. On the phone, swipe left from **Control**.

The page shows a small picture of the current scene, your scenes, the microphones and other sounds, recording and the live stream.

- **Take a break** switches to a scene that you choose and mutes the microphones. The second tap brings back the scene and only the microphones that were on.
- **Sound** has a volume slider and a live level for each sound. The scale matches the one in OBS.
- The layers button on the picture lists the sources of the current scene, so you can show or hide each one.
- **Save** keeps the last moments as a video. If **Replay Buffer** is off in the output settings of OBS, the button tells you where to switch it on.
- **Studio** switches on the studio mode of OBS. Tap a scene to prepare it, look at its picture, then tap **Switch**. Viewers see nothing until then. If somebody prepared another scene in the meantime, StatHop asks you to look again.
- Turn the phone on its side for a desk of big buttons beside your keyboard. This view has no picture.
- Starting and ending a live stream takes a press of one second. You can also switch this off for all phones.
- Before you go live, the phone tells you which service OBS streams to, whether the mic is on and how much space is left for a recording.
- At the end, OBS can show a goodbye scene for 10 seconds. **Stay live** calls it off.
- If OBS is closed, the phone can open it on the PC.

While you are live, every page of StatHop on the phone shows a strip with the time, the scene and a mic button. The strip changes and the phone vibrates, where the browser allows it, when frames are dropped, the stream breaks off or the PC stops answering. iPhone browsers do not vibrate. Tap the strip to see the dropped frames of the last 5 minutes and what to try. The warning works while StatHop is open on the screen of the phone. You can switch it off on the PC.

For OBS on the same PC, StatHop reads the port and password from the settings of OBS for each connection and does not keep them. Your phone never receives the password or the stream key, and what it does receive is encrypted. Pictures and sound levels are read only while a phone shows them.

#### OBS on another PC

Use this when you play on one PC and stream from a second one. StatHop runs on the PC that your phone is paired with.

1. In OBS on the other PC, open **Tools → WebSocket Server Settings**, switch the server on and select **Show Connect Info**.
2. In StatHop, open **Remote control → Control OBS → OBS on another PC in the same network**. Enter the address, port and password, then select **Connect**.
3. If Windows on the other PC asks about its firewall, allow OBS on private networks.

OBS does not encrypt this connection. StatHop therefore accepts only addresses inside a private network and never asks OBS there for its stream settings, because that answer has the stream key. The password is protected for your Windows account and is not sent to the phone. StatHop cannot open OBS on the other PC. If that PC loses its network during a stream, the phone tells you within about 10 seconds.

### Approve AI tools (experimental)

AI coding tools stop and ask before some commands. Your phone can answer them.

<table>
  <tr>
    <td><img src="docs/images/screens/phone-approve.png" width="280" alt="Claude Code wants to run a command, with the folder, the whole command, Deny and Allow once"></td>
    <td><img src="docs/images/screens/phone-approve-edit.png" width="280" alt="Claude Code on another computer wants to edit a file, with the removed and added lines"></td>
  </tr>
  <tr>
    <td align="center"><b>A command</b></td>
    <td align="center"><b>A change to a file, asked by another computer</b></td>
  </tr>
</table>

1. On the PC, open **Remote control → Approve AI on the phone** and switch on the tools you use. Switching one off removes what StatHop added. StatHop keeps a backup of each settings file that it changes.
2. Finish the step for your tool:

| Tool | What to do | On the phone |
| --- | --- | --- |
| Claude Code (terminal, editor or the Code tab of the Claude app) | Nothing. A running session may need a restart. | Allow or deny |
| Claude Cowork | StatHop opens a folder with `StatHop-Cowork.zip`. In the Claude app, open **Customize → Plugins → Add → Upload plugin** and choose it. | Allow or deny |
| Codex | Open **Settings → Hooks** in Codex and trust the StatHop hook. Then quit Codex completely and open it again. | Allow or deny |
| OpenCode 1 and 2 | Quit OpenCode completely and open it again. | Allow or deny |
| Antigravity (app, IDE and command line) | Restart it. | Allow or deny commands, MCP tools and files outside the project |
| Cursor | Restart it if nothing appears. | A notice only |

3. Switch on your phone in the same place. Only remembered phones appear there.
4. Keep StatHop open on the phone, and choose **Send a test** to try it.

The phone then shows the tool, the folder and the whole command, with **Allow once** and **Deny**. Commands that StatHop recognizes as risky, such as deleting files, need a long press. That list cannot be complete, so read a command before you allow it.

- StatHop never allows anything by itself. If the phone is locked, does not answer or StatHop is closed, the tool asks on the PC as usual. Codex waits up to 45 seconds for the phone first and Antigravity up to 30 seconds, but only while StatHop is open on it.
- Cursor ignores an approval from another program. When a command has not finished after 10 seconds, the phone tells you that Cursor may be waiting, and **Open PC screen** lets you answer there. A command that simply takes long shows the same notice.
- Antigravity does not tell StatHop when it wants to ask. StatHop reads its global rules to guess. If Antigravity already runs commands without asking, leave it off here.
- Sessions that run in the cloud, such as Claude Code or Codex on the web, and regular Claude chats do not reach StatHop.
- A browser page cannot notify a locked phone. This works best with the phone standing next to your PC.
- Several sessions can ask at the same time. The card names the session and shows **1/3**. Tap that to look at the next question before you answer. Each answer goes only to the session on the card.
- Swipe the card down or tap outside it to hide it without an answer. **AI 1** at the top brings it back. Codex and Antigravity then ask on the PC at once.
- Questions with several choices, plans and very long changes stay on the PC.
- The questions and answers are encrypted, and the phone signs its request. Anyone who can unlock the phone can approve commands, so choose only your own.

## Use one phone with several computers

*Experimental.* Link your computers once. Then the phone moves between them with two taps and no new QR code.

<table>
  <tr>
    <td><img src="docs/images/screens/phone-switch.png" width="280" alt="List of three computers on the phone, with the one in use marked"></td>
    <td><img src="docs/images/screens/phone-computers.png" width="280" alt="All computers with CPU, memory and battery, and Claude Code waiting on the laptop"></td>
  </tr>
  <tr>
    <td align="center"><b>Choose a computer</b></td>
    <td align="center"><b>All computers</b></td>
  </tr>
</table>

1. Open the StatHop window on the computer that you want to add. Both computers must share a private network, by cable or Wi-Fi.
2. On the phone, open the settings and choose **Add another computer**. StatHop lists the computers it finds. If yours is missing, type the address shown under **Devices → Computer** on it.
3. Type the 6 digits that the other computer shows, then choose a name and a color.

The last button of the navigation now shows the computer in use. Tap it to choose another one. The phone stays on the same page, such as the trackpad, and StatHop first releases every mouse button and key on the computer you leave.

You can also start from a PC, under **Devices → Computer → Search this network**.

![Computer tab of the Devices page with two linked computers, their permissions and the search for another one](docs/images/screens/pc-computers.png)

**All computers**, in the same list, shows every computer with its CPU, memory and battery, updated every 5 seconds. There you can lock or mute one without moving to it. **Lock** appears for a computer that allows it under **Remote control**.

To answer AI tools of every computer from the page you are on, switch on **Approve AI tools** for the link on each computer that runs them. The card names the computer that asks, and your answer goes only there. Tap the name to move to that computer first. The question then waits behind **AI 1**.

- Each computer decides what phones from another one may do. Open **Devices → Computer** on it to change that. Viewing the screen asks first, and approving AI tools is off until you switch it on there.
- The home screen icon always opens the computer that you paired by QR code, so that one must be on. The others only have to be on when you move to them.
- A question on a computer that goes off disappears from the phone within about 10 seconds. If your answer could not be delivered, the phone says so.
- Forgetting a phone on one computer also removes it from the linked ones. A computer that is off does this when it comes back.
- Removing a link takes away every phone that came through it.

## StatHop Pro

StatHop is one app. Everything works without an account except four parts, which open with StatHop Pro:

| | Free | Pro |
| --- | --- | --- |
| Control the PC from another network | – | ✓ |
| Approve AI tools on the phone | – | ✓ |
| One phone for several computers | – | ✓ |
| Market | 5 coins | 30 symbols with Vietnamese and US stocks |

**Try all of it for 14 days.** Enter your email under **Settings → StatHop Pro**, then the 6 digits that arrive by email. You need no card, and nothing is charged when the trial ends. Each email and each PC can have one trial.

A year costs 19.90 USD or 499,000 VND and does not renew by itself. Buy it under **Settings → StatHop Pro**: scan a QR code with a banking app in Vietnam, or pay by card on the page of Polar. Pro switches itself on when the payment arrives. You can also [buy it in a browser](https://pay.stathop.cc) with the same email. One email covers 3 PCs. To move to another PC, sign in there and choose the one it replaces.

StatHop checks Pro about once a week and works for 30 days without internet access. When a year of Pro ends, it stays open for 7 more days; a trial ends on its last day. After that only the four parts close; your links, symbols and settings stay.

### Use the PC from another network

![Use from other networks on the PC, with the address for the phone, a QR code and two phones](docs/images/screens/pc-other-networks.png)

1. On the PC, open **Remote control**, switch on **Use from other networks** and choose a 6-digit PIN.
2. On the phone, open **pc.stathop.cc** on any network and add it to the home screen.
3. Sign in there with the email of StatHop Pro and the 6 digits that arrive by email.
4. Choose the PC and type its PIN. The phone needs the PIN only once for each PC.

- The PC must be on and online. StatHop cannot wake a sleeping PC from another network yet.
- No port has to be opened on the router. Both sides connect to a relay server.
- The phone encrypts everything for your PC, and only your PC can read it. The relay sees the address and the amount of data.
- The PIN stays on the PC. After 5 wrong tries the PC takes no PIN for 15 minutes, and after 15 in a day you have to choose a new one. Windows shows a notification then, and also when a new phone gets in.
- A phone that knows the PIN may view and control the screen without a question at the PC, because nobody is there to answer. Switch off **View the screen without asking** next to the phone to be asked.
- A phone keeps its rights at home and away apart. Remove one and the other stays.

## Use StatHop with Tailscale

[Tailscale](https://tailscale.com) puts your own devices in one private network, wherever they are. With it, StatHop works from another network and on a VPS or rented server. This needs StatHop on Windows or Linux.

1. Install Tailscale on the computer and on the phone, and sign in with the same account.
2. If the computer has no local network, StatHop uses Tailscale by itself. Otherwise open **Devices → Advanced** and choose **Tailscale** under the local network. On Linux, choose the network on the StatHop page.
3. Scan the QR code while Tailscale is on in the phone.

The bookmark then works at home and away, as long as Tailscale is on in both devices. StatHop listens on one network at a time, so phones without Tailscale cannot connect while it is chosen. Every device in your Tailscale network can open the StatHop page, but only paired phones can use it.

StatHop does not open itself to the internet. Do not forward its port on your router.

## Block ads

StatHop includes a DNS filter for known advertising domains. **It is off until you turn it on**, because it changes the DNS settings of the PC. If you used StatHop before v1.0.3, your setting stays as it was.

Go to **Settings → Ad filtering → DNS ad blocking** to turn it on. The system asks for permission to change DNS. From then on the filter starts together with StatHop, and on macOS and Linux it asks for the password each time. In the same place you can pause it for 15 minutes, allow specific domains or turn it off, which restores your previous DNS settings.

From the same section you can also:

- **Share the filter over Wi-Fi** so a phone on the same private network can use it. Set the phone's DNS back to automatic before you stop sharing, quit StatHop or put the PC to sleep, or the phone may lose internet access.
- **Install the YouTube extension for Chrome**, which hides sponsored items and skips ads when YouTube allows it.

DNS filtering cannot remove ads served from the same domain as the content, including many YouTube ads.

## Privacy and security

- At home, phones connect directly to your computer over the local network. Text and files do not pass through a StatHop server.
- With **Use from other networks**, a relay server passes the data on. It is encrypted between the phone and your PC, and the relay cannot read it.
- StatHop Pro sends your email, the name of the PC, its Windows version and the public key for other networks to the license server, and nothing else. Your PIN never leaves the PC.
- **The default QR code uses HTTP.** Use it only on a private network you trust. If you have a certificate and hostname that your phone trusts, you can set up HTTPS under **Settings → Session duration and HTTPS**.
- **The PC screen is encrypted on its way to the phone**, also over HTTP, together with your taps and typing. A remembered phone signs its request, so someone who only listens on the network cannot open the view. HTTP does not protect the StatHop page itself from someone who can change traffic on your network. Use HTTPS if that is a concern.
- **Linked computers trust each other only after you typed 6 digits** that one of them shows for 2 minutes. A wrong digit replaces all of them, and a request ends after 3 mistakes. StatHop shows digits, and can be found by unknown computers, only while its window is open. Messages between linked computers are encrypted, and a recorded message does not work again.
- **Approving AI tools from the phone is off** until you switch on the tool and the phone. Commands do not appear in the activity log.
- Never share a pairing link. It gives access to your computer until it is used or expires.
- **A lasting code for shortcuts is off** until you switch it on in the phone's settings. It only types text on one line at the cursor and never presses Enter. Over HTTP, someone who can watch your Wi-Fi network could take it. It ends when you switch it off or remove the phone from the PC. **Disconnect** on the PC only pauses it, until the phone connects again or StatHop restarts.
- You can change a phone's permissions, disconnect it, or use **Revoke all devices** to remove every phone at once.
- **Hide personal details on the phone** keeps the PC name, AI plans, email addresses and the titles of events and reminders off the phone.
- **Lock the window when you are away** asks for Windows Hello, a PIN or your Windows password before StatHop opens again. It hides the window from people at your desk. It does not protect files in your Windows account.
- Reminders and countdowns that you add on the phone are saved on the PC. Notifications appear on the PC, and on the phone while StatHop is open there.
- StatHop backs up its settings and reminders every day and keeps 14 copies on the PC. They contain no keys, passwords or paired phones.
- The activity log stays on the PC. It does not contain text, file names, links or pairing codes.
- Some features contact outside services: weather (Open-Meteo), market prices (Binance, and DNSE and Alpaca if you add a key, only while someone looks at them; they receive the symbols you follow), update checks and downloads (GitHub), the websites you add as shortcuts (to get their icon), and any AI, calendar or CI source you connect. Your phone's keyboard may use the internet for dictation. If you agree to **Online speech recognition**, the **Dictate** button sends your voice from the browser to the service of its maker, such as Google or Apple. StatHop does not receive the sound.

![Settings page with general, phone appearance, security, backup, file, ad filtering and update options](docs/images/screens/pc-settings.png)

## macOS and Linux (experimental)

Download the archive for your computer from the [latest release](https://github.com/qthanhfc/StatHop/releases/latest). StatHop opens in your browser and shows the pairing QR code. When you close the page, StatHop keeps running. Open it again from its icon, or choose **Quit StatHop** at the bottom left to end it.

**macOS**

1. Choose Apple Silicon or Intel and move the app to **Applications**. If macOS blocks it because it is not notarized, choose **System Settings → Privacy & Security → Open Anyway**.
2. The first time a phone types or moves the mouse, macOS asks for **Accessibility**. The first time it views the screen, macOS asks for **Screen Recording**. Allow both under **System Settings → Privacy & Security**, then open StatHop again.
3. Until StatHop is notarized, macOS asks for these two again after each update.

**Linux**

1. Extract the archive and start `./stathop` from your desktop, not over SSH. **Settings → Add to the app menu** makes an entry for next time.
2. On Wayland, the desktop asks once to share the screen and the keyboard. Choose the screen, switch on **Allow Remote Interaction** and select **Share**.
3. Some parts use programs that your distribution may not have installed. [Linux desktop setup](docs/advanced.md#linux-desktop-setup)

## Troubleshooting

| Problem | What to try |
| --- | --- |
| The page opens but no button works | The browser is too old. iPhone 6, 6 Plus and older stop at iOS 12 and cannot run StatHop. Update iOS on a newer iPhone, or update Chrome on Android. |
| StatHop shows no QR code | The PC needs an address in a local network. A VPS or rented server usually has only an internet address, so it needs [Tailscale](#use-stathop-with-tailscale). If StatHop says that port 47745 is in use, quit StatHop in the other Windows session. |
| The phone cannot open the page | Check that StatHop is running and both devices are on the same network. Guest Wi-Fi often blocks devices from reaching each other. |
| Another computer is not found or does not answer | Open the StatHop window on it. Check that both computers are on the same network and that the firewall allows StatHop on private networks. Linked computers use port 47746 next to 47745. Guest Wi-Fi often blocks devices from reaching each other, so try the address under **Devices → Computer**. |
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

On macOS or Linux, this builds a small version that types text from the phone and receives files. The download from the releases page has every feature:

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

**Key for Vietnamese stocks, under Data sources → Market**

![Dialog with the steps to get a DNSE key and fields for the key and the secret](docs/images/screens/pc-market-key.png)

The other pages appear above: [Screen layout](docs/images/screens/pc-layout.png), [Data sources](docs/images/screens/pc-data-sources.png), [Market](docs/images/screens/pc-market.png), [Alerts & automation](docs/images/screens/pc-alerts.png), [Remote control](docs/images/screens/pc-remote-control.png), [Inbox & sharing](docs/images/screens/pc-inbox.png), [Devices](docs/images/screens/pc-devices.png), [linked computers](docs/images/screens/pc-computers.png) and [Settings](docs/images/screens/pc-settings.png).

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

![Control tab in landscape with the trackpad, media controls and shortcuts](docs/images/screens/phone-control-landscape.png)

</details>

## License

The code in the [public repository](https://github.com/qthanhfc/StatHop) is available under the [MIT License](LICENSE). The downloads also contain the parts of StatHop Pro, the control of OBS Studio and the full version for macOS and Linux. These are not in that repository and are not open source.
