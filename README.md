<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/shiplog-banner-dark.png">
    <img src="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/shiplog-banner.png" alt="ShipLog" width="100%">
  </picture>
</p>

<p align="center">
  <a href="https://github.com/junkerderprovinz/shiplog/actions/workflows/lint.yml"><img src="https://img.shields.io/github/actions/workflow/status/junkerderprovinz/shiplog/lint.yml?branch=main&label=Lint&style=for-the-badge&logo=go&logoColor=white" alt="Lint" height="36"></a>&nbsp;
  <a href="https://go.dev"><img src="https://img.shields.io/badge/Language-Go-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go" height="36"></a>&nbsp;
  <a href="https://ca.unraid.net/apps/shiplog-1lpuit5150ztw5"><img src="https://img.shields.io/badge/Unraid-Plugin-f15a2c?style=for-the-badge&logo=unraid&logoColor=white" alt="Unraid" height="36"></a>&nbsp;
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-AGPL--3.0-blue?style=for-the-badge&logo=gnu&logoColor=white" alt="License: AGPL-3.0" height="36"></a>
</p>

<br>

<p align="center">
⚓ <b>ShipLog</b> reads the changelog before you update, right inside Unraid's native <b>Docker tab</b>. Next to each container it shows <b>what actually changes</b> between your running image and the newest: the release notes, a deterministic <b>risk badge</b> (patch / minor / major), the real <b>version jump</b> (e.g. 1.7 → 1.8) and the <b>known vulnerabilities</b> of the running image, with the ones the update closes.<br>
<br>
<b>Read-only</b> until you switch on its auto-update, which hands the work to Unraid's own update and backs up first when your fortress has a backup app. Optional: AI changelog summaries from a model server on your own network or through OpenRouter, and messages through Unraid's notifications, a chat or push service, mail or a webhook.
</p>

<br>

<p><a id="table-of-contents" href="#table-of-contents"><picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/table-of-contents-dark.svg"><img src=".github/assets/sections/table-of-contents.svg" alt="Table of Contents" width="100%"></picture></a></p>

1. [Download](#1-download)
2. [Support](#2-support)
3. [What it looks like](#3-what-it-looks-like)
4. [What it does](#4-what-it-does)
5. [Getting started](#5-getting-started)
6. [How AI is used here](#6-how-ai-is-used-here)

<br>

<p><a id="1-download" href="#1-download"><picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/1-download-dark.svg"><img src=".github/assets/sections/1-download.svg" alt="1. Download" width="100%"></picture></a></p>

<!-- download-buttons: written by scripts/gen_download_buttons.py -->
<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/group-server-dark.svg"><img src=".github/assets/sections/group-server.svg" alt="Server" width="100%"></picture>
</p>
<p align="center">
  <a href="https://ca.unraid.net/apps/shiplog-1lpuit5150ztw5"><img src="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/download-buttons/buttons.svg?v=c0474bbdf5ec#svgView(viewBox(-23.082,-20.153,888.064,285.606))" alt="Install the plugin from Unraid&#x27;s Community Applications" width="168.773" height="54.278"></a>
  <a href="https://github.com/junkerderprovinz/shiplog/releases/latest"><img src="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/download-buttons/buttons.svg?v=c0474bbdf5ec#svgView(viewBox(890.918,-20.153,888.064,285.606))" alt="Download the source archive" width="168.773" height="54.278"></a>
</p>
<!-- /download-buttons -->

<br>

<p><a id="2-support" href="#2-support"><picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/2-support-dark.svg"><img src=".github/assets/sections/2-support.svg" alt="2. Support" width="100%"></picture></a></p>

<p align="center">
A one-knight job: I build it, keep it running, work through the issues and add what people ask for, until nothing is missing. It is free, with no accounts, no telemetry, no ads and no paid tier. No asterisk anywhere. Nothing readable ever leaves your own walls. Forged on evenings and weekends, with heart and stubbornness.
</p>

<p align="center">
If it has earned a place on your server or computer, toss a coin to your knight: it helps cover the costs and keeps the project alive. It also makes this knight's heart beat a little faster. Three ways below, whichever suits you.
</p>

<!-- give-buttons: written by scripts/gen_download_buttons.py -->
<p align="center">
  <a href="https://buymeacoffee.com/junkerderprovinz"><img src="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/download-buttons/buttons.svg?v=c0474bbdf5ec#svgView(viewBox(1804.918,-20.153,888.064,285.606))" alt="Buy me a coffee" width="168.773" height="54.278"></a>
  <a href="https://www.paypal.com/donate/?hosted_button_id=76FVV52TKXTUS"><img src="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/download-buttons/buttons.svg?v=c0474bbdf5ec#svgView(viewBox(2718.918,-20.153,888.064,285.606))" alt="PayPal" width="168.773" height="54.278"></a>
  <a href="https://junkerderprovinz.github.io/junkerderprovinz/"><img src="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/download-buttons/buttons.svg?v=c0474bbdf5ec#svgView(viewBox(3632.918,-20.153,888.064,285.606))" alt="Donate with crypto" width="168.773" height="54.278"></a>
</p>
<!-- /give-buttons -->

<br>

<p><a id="3-what-it-looks-like" href="#3-what-it-looks-like"><picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/3-what-it-looks-like-dark.svg"><img src=".github/assets/sections/3-what-it-looks-like.svg" alt="3. What it looks like" width="100%"></picture></a></p>

In the Docker tab and the changelog window, the containers, release notes and vulnerabilities are made up. The status page shows public images at older versions running in a test sandbox.

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/screenshots/shiplog-1.png"><img src="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/screenshots/shiplog-1-light.png" alt="The ShipLog changelog window for an update from v3.2.0 to 3.7.19 with a minor badge, the known vulnerabilities and the release notes, over the Docker tab" width="100%"></picture><br>
  Click a container's chip in Unraid's Docker tab and read what changed, version by version.
</p>

<br><br>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/screenshots/shiplog-2.png"><img src="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/screenshots/shiplog-2-light.png" alt="Unraid&#x27;s Docker tab with eight containers, each with ShipLog&#x27;s changelog chip, a risk dot and a count of the known vulnerabilities" width="100%"></picture><br>
  Every container gets a changelog chip with its risk as a coloured dot.
</p>

<br><br>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/screenshots/shiplog-3.png"><img src="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/screenshots/shiplog-3-light.png" alt="The list of known vulnerabilities in the ShipLog window with those the update closes marked, over the Docker tab" width="100%"></picture><br>
  ShipLog lists the known critical and high vulnerabilities of the running image.
</p>

<br><br>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/screenshots/shiplog-4.png"><img src="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/screenshots/shiplog-4-light.png" alt="The ShipLog status page with six containers, their running and newest versions, a risk badge, the known vulnerabilities and the changelog source" width="100%"></picture><br>
  The status page shows the same data outside the Docker tab, with the risk, the known vulnerabilities and the source of the notes.
</p>

<br><br>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/screenshots/shiplog-5.png"><img src="https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/.github/assets/screenshots/shiplog-5-light.png" alt="The window for a new notification channel in ShipLog with a tile for each service, over the settings page" width="100%"></picture><br>
  Get your messages through Unraid's own notifications, a chat, a push service, mail or a webhook.
</p>

<br>

<p><a id="4-what-it-does" href="#4-what-it-does"><picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/4-what-it-does-dark.svg"><img src=".github/assets/sections/4-what-it-does.svg" alt="4. What it does" width="100%"></picture></a></p>

- **What changed since your version.** A Changelog chip sits on every container in the Docker tab, inside folders too. Its window shows the release notes between your running tag and the newest, with the real version jump.
- **A risk badge you can trust.** Patch is low, minor medium, major high. A release note in the span that flags a breaking change, such as a required migration, raises it to critical and sends an alert. An update that closes a critical vulnerability, or one that is already used in attacks, moves up a step.
- **Known vulnerabilities.** A second chip counts the known critical and high vulnerabilities of the running image. It leads with the ones a fix is available for and shows the ones with no fix yet dimmed beside them, and only the first kind colours the chip. The window shows each one as a tile in the colour of its rating, those with a fix first, and marks the ones the newest image closes. A vulnerability on [CISA's list of known exploited ones](https://www.cisa.gov/known-exploited-vulnerabilities-catalog) comes before all others, in the window and on the chip. When the Debian, Ubuntu or Alpine release an image is built on gets no more security updates, the window says since when. When no update closes them, it suggests asking the project for a fixed image or switching to another tag or image. The status page and the notifications name them too. The package list comes from the image's registry or from inside the container, and only package names and versions go to an open vulnerability database at api.osv.dev. CISA's list and the end dates from endoflife.date are downloaded whole once a day, so those requests say nothing about your containers. Your distribution's own rating of a flaw counts before the raw score, and kernel packages are left out, since a container runs on the host's kernel. The check is on by default and can be switched off under **Settings → ShipLog → Updates**.
- **Only real updates.** The image behind the container's own tag decides whether there is an update, not the highest version tag in the registry, which is often an old date tag or another channel. A container pinned to a version gets a hint when a newer one exists, never an update it cannot pull.
- **New containers within a minute.** A container you install from a template, or one Unraid recreates after an update, gets its chip within a minute and does not wait for the next scheduled check.
- **Honest when it does not know.** If no changelog can be found, it says so and shows what it does know. Digest-pinned and locally built images are labelled as such instead of showing a bogus update.
- **Fix a wrong changelog source.** Point any image at the right GitHub repository or at a changelog file such as `CHANGELOG.md`. The choice survives container recreation.
- **Warns about dead ends.** An app pulled from Community Applications, an image gone from its registry or an archived source repository replaces the chip with a red badge. An app Community Applications only hides from its default search gets an amber one. Both Community Applications verdicts go only to apps that came from there, never to your own images and templates.
- **Plugins and templates as Community Applications sees them.** In the Plugins tab, a plugin Community Applications marks as deprecated or has removed says so, with its reason. A plugin's changelog window links its support thread and, when it lives on GitHub, its repository. A container whose template in Community Applications has options your copy lacks says so in the Docker tab, and its changelog window sets the two side by side. **Hide hint** in that window takes the note off the row until the template gets another option. The window also links the template itself and, when it lives on GitHub, its history. ShipLog changes nothing there: you take new options over by editing the container in Unraid.
- **Updates through Unraid.** An Update all button and an optional scheduled auto-update, limited to the level you choose, hand the work to Unraid's own update. ShipLog skips a container that already runs the newest image and checks afterwards that the new image really runs. Containers you update by hand can be left out of the auto-update one by one, in the settings or from the switch in their changelog window. The engine itself touches Docker only to start a container an update lost and to hold the old image while an update runs.
- **A backup first, and a way back.** In a fortress with a backup app on the same server, every auto-update waits for a backup of its container. If the new image fails its check or turns unhealthy, ShipLog puts the container back on the old image. Your appdata stays as it is, and the backup from before the update waits in BombVault.
- **Optional extras, off by default.** Changelog summaries from a model server on your own network or through OpenRouter, and messages on the channels you pick: Unraid's own notifications, a chat or push service, mail or a webhook.
- **26 languages**, following Unraid's own setting.

<br>

<p><a id="5-getting-started" href="#5-getting-started"><picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/5-getting-started-dark.svg"><img src=".github/assets/sections/5-getting-started.svg" alt="5. Getting started" width="100%"></picture></a></p>

On Unraid, install ShipLog from [Community Applications](https://ca.unraid.net/apps/shiplog-1lpuit5150ztw5). It is a plugin, not a container. You can also paste this address under **Plugins → Install Plugin**:

```
https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/plugin/unraid/shiplog.plg
```

The chips appear in the Docker tab after the first check. The settings are under **Settings → ShipLog**, where a [GitHub token](#github-token) raises the rate limit for release notes, the auto-update is switched on and the status page opens.

Running your own images or templates? [docs/own-apps-checklist.md](docs/own-apps-checklist.md) lists what to set so that both Unraid's update column and ShipLog stay right.

### GitHub token

Without a token, GitHub answers only about 60 requests an hour. With many containers that runs out quickly, and changelogs stay empty until the next hour. A free token raises the limit to about 5,000.

1. Sign in to GitHub and open [Personal access tokens (classic)](https://github.com/settings/tokens).
2. Click **Generate new token**, then **Generate new token (classic)**.
3. Enter a note such as `ShipLog`, pick an expiration and leave every scope unticked. Public release notes need none of them.
4. Click **Generate token** and copy it right away, because GitHub shows it only once.
5. In Unraid, open **Settings → ShipLog → Sources**, paste it under **GitHub token** and click **Check**.

The line under the field shows whether GitHub still accepts the token and when it expires. ShipLog asks once a day and sends you a message a week before that date, and another one if GitHub rejects the token. Then create a new one and paste it in the same place.

### Notifications

ShipLog can tell you when it first sees an update. An update that auto-update will apply shows up in the run's summary instead, unless it is critical, because breaking notes may ask you to do something before the pull. Under **Settings → ShipLog → Notifications**, **Add a channel** opens a window with a tile for each service: Unraid's own notifications, which reach every agent you set up there, the common chat and push services, a notification gateway, mail and webhooks. A service can be added more than once. Each channel has its own switch, sends everything or only what went wrong, and has a test that works before you save. Below the channels, **Update notices** can gather the updates one check finds into a single message, riskiest first, and can hold back the message for an update below the risk you pick. **Newer templates** sends a message when a container's template in Community Applications gets an option your copy lacks, once for each option. **Expiring tokens** sends a message a week before your GitHub token or OpenRouter key expires, and when a provider stops accepting a token. Docker Hub doesn't say when a token expires, so for that one only the second message comes. The first three are off by default, the last one is on. Every change is saved as you make it and takes effect without a restart, and a token or password you saved is never shown again.

### Fortress

ShipLog can join the fortress your other apps share. Under **Settings → ShipLog → Fortress**, the card takes your phrase, the twelve words. ShipLog keeps its own keys only, never the phrase. **Leave** asks once more on its own button. ShipLog then shows as stepped out and keeps its keys, and **Rejoin** brings it back without the phrase.

Once it is in, the other apps of the fortress can see how ShipLog is doing: how many containers have an update, which ones look risky, and the auto-update log. A backup app on the same server backs up each container before ShipLog's auto-update touches it. If the backup fails, the update waits and ShipLog tells you why. A container that needs no backup gets **Update without a backup** in its changelog window. ShipLog waits 30 minutes at most for a backup. To change that, set `AUTOUPDATE_BACKUP_MINUTES` in `/boot/config/plugins/shiplog/shiplog.cfg`.

A maintenance plan in another app can also ask ShipLog to update chosen containers, with the same backup and the same way back.

With TollRoll in the fortress and its notification hub switched on, ShipLog hands its messages to TollRoll, which sends them through its own channels and keeps quiet hours. The Notifications tab says so while it does, and once an update is applied, ShipLog tells TollRoll that its message is over. While no TollRoll takes them, ShipLog sends them through its own channels as before.

<br>

<p><a id="6-how-ai-is-used-here" href="#6-how-ai-is-used-here"><picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/6-how-ai-is-used-here-dark.svg"><img src=".github/assets/sections/6-how-ai-is-used-here.svg" alt="6. How AI is used here" width="100%"></picture></a></p>

One knight builds this, and AI is one of the tools I work with, the same way I work with an editor or a compiler. It helps me write code and documentation and it checks my work, and that saves me a good many evenings. It does not make the decisions, though. I read and understand everything before it ships, and if something here breaks, that is on me and not on the tool.

You do not have to take my word for it. The code is open and every release note is written by hand. The issue tracker shows how problems actually get handled, including the ones I got wrong the first time. If you find something that is not right, open an issue and I will look at it.

<br>

Questions, bugs, ideas or feature requests? Please [open a GitHub issue](https://github.com/junkerderprovinz/shiplog/issues).

<sub>ShipLog is licensed under the AGPL-3.0, which covers the code only: the name "ShipLog" and its logo are reserved, so a fork needs its own name and branding.</sub>
