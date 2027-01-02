<p align="center">
  <img src="stage_mgr_go/resources/icon.png" width="128" height="128" alt="Stage Manager for Windows icon">
</p>

<h1 align="center">Stage Manager for Windows</h1>

<p align="center">
  macOS Stage Manager, on Windows.
</p>

<p align="center">
  <a href="README.zh-CN.md">简体中文</a> · <strong>English</strong>
</p>

<p align="center">
  <a href="https://github.com/jr-xing/stage-manager-for-windows/releases"><img src="https://img.shields.io/github/v/release/jr-xing/stage-manager-for-windows" alt="Release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/e1roy/stage-manager-for-windows" alt="MIT License"></a>
  <img src="https://img.shields.io/badge/platform-Windows%2010%2F11-0078D4" alt="Windows 10/11">
</p>

https://github.com/user-attachments/assets/f4daac9c-b26c-4e96-9bc8-a819a0c0be8e


macOS Stage Manager, recreated on Windows right down to how switching feels.

- **Moves like the Mac**: the flight curve and arc are matched to a macOS recording, frame by frame. [See how it was measured](docs/mac%20台前调度动画曲线分析.md) (in Chinese)
- **Keeps your habits**: Alt+Tab and the taskbar work as usual.
- **Multiple displays**: each one has its own stage.
- **Windows come back as they were**: same size, same place, and all back on the desktop when you quit.

## Install

Download the installer from [Releases](https://github.com/jr-xing/stage-manager-for-windows/releases/latest) and run it. It works on 64-bit Windows 10 and 11, and doesn't need admin rights.

> [!NOTE]
> The installer isn't signed, so Windows may warn about an unknown publisher. Click "Run anyway".

## Getting started

Once it's running, click a card at the edge of the screen to switch apps. Drag a card onto the desktop to keep two apps on stage together, or hold it over another card for a moment and let go to group the two. Drag files onto a card and wait a moment: its app comes on stage, ready for you to drop them. Press Win+Tab to see every window, arranged by stage; drag a window onto another stage to move it there, or onto an empty spot to give it a new one.

You can also:

- **Drag windows into the strip**: drop one on a card to add it to that group, or between cards to give it a card of its own.
- **Go through the stage's windows** with Alt+`, the last used first. Alt+Tab can go through the stages instead of every window, once you turn that on.
- **Give a window its own stage** with Win+W. Ctrl+click tiles in the list at the top of the strip to move several together.
- **Name a stage** from its card's right-click menu.
- **Open new windows on the current stage** instead of a new one: choose it under Exceptions, where you can list apps that always get their own.

The keys can be changed or turned off under Shortcuts. Win+W is Windows' key for Widgets, which the taskbar still opens. Chrome and Edge windows show the icon of their profile, and you can set how many icons a card shows under Sidebar.

Left-click the tray icon to open the settings, where you can change the strip's position, size and behavior. If there are apps you'd rather leave alone, such as games, add them under Exceptions, or press Ctrl+Shift+D (you can change it under Shortcuts) with the app in front; press it again to bring the app back. A red or green outline and a short message confirm the change.

## Good to know

- Cards show each window as it looked when it stepped aside, not a live view. Some games and protected videos show only an icon.
- Apps running as administrator may not step aside or switch properly.
- A few apps, such as JetBrains IDEs, may flicker briefly when their picture is taken.

## Privacy

No data is collected. The app only goes online to check GitHub for a new version, and you can turn that off in the settings.

## Feedback and contributing

Found a problem or have an idea? [Open an issue](https://github.com/e1roy/stage-manager-for-windows/issues). If you'd like to work on the code, the [developer guide](stage_mgr_go/README.md) (in Chinese) has the full feature reference and build instructions. The [release notes](release-notes/) cover what changed in each version.

## Acknowledgements

This is a fork of [@e1roy](https://github.com/e1roy)'s [Stage Manager for Windows](https://github.com/e1roy/stage-manager-for-windows), which grew out of [stage-bar](https://github.com/renkai9418/stage-bar) by [@renkai9418](https://github.com/renkai9418), and its interface is built with [MyGo](https://github.com/egoist/mygo). Some features, such as grouping cards and switching apps while dragging files, draw on [@wangzzyy](https://github.com/wangzzyy)'s [fork](https://github.com/wangzzyy/stage-manager-for-windows). Thanks to them all.

Released under the [MIT License](LICENSE).
