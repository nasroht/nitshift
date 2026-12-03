# nitshift

> *Stop fighting `Win + Alt + B` on your OLED.*  
> A tiny, zero-dependency Windows Go daemon & CLI that keeps **Windows HDR ON** for your desktop, YouTube HDR / RTX Video HDR, and real HDR games — and automatically drops the monitor into **true hardware SDR** when specific games launch, restoring HDR once they close.

---

## Why `nitshift`?

OLED monitors on Windows 11 have an annoying split personality:

- You want **Windows HDR ON** on the desktop so **native HDR games**, **YouTube HDR streams**, and **NVIDIA RTX Video HDR** work automatically.
- Some games (like **World of Warcraft**, strategy titles, and 2D/UI-heavy games) lack proper native HDR, trigger eye-searing static white UI text, wash out under Windows' piecewise sRGB tonemapping, or suffer aggressive OLED ABL dimming.
- Switching HDR on **Alt-Tab focus** causes a 1–2 second black-screen HDMI/DP handshake every single time you check Chrome or Discord.

**`nitshift` solves this at the process boundary:**

- **Switches on game launch & exit, not Alt-Tab** — Alt-Tabbing to Chrome, Discord, or Spotify while your game is open stays cleanly in SDR with **zero flicker**.
- **Respects manual `Win + Alt + B` overrides** — Only records "restore HDR on exit" if HDR was actually ON before the game started, and never fights you if you toggle `Win + Alt + B` mid-game.
- **Handles multiple games & launcher handoffs** — Stays in SDR until **all** denylisted executables have exited, with a configurable exit debounce (`2500 ms`) so quick relaunches don't double-flash your monitor.
- **Native Win32 `DisplayConfig` API** — Zero third-party dependencies, single static `.exe`, uses `DisplayConfigGetDeviceInfo` / `DisplayConfigSetDeviceInfo` directly.

---

## Quick Start

### Build from source (Go 1.24+)

```powershell
git clone https://github.com/nasroht/nitshift.git
cd nitshift
go build -trimpath -ldflags="-s -w" -o nitshift.exe ./cmd/nitshift
```

### Usage

```powershell
# Show HDR/SDR state, bit depth, and SDR white level for all active displays
.\nitshift.exe status
.\nitshift.exe status --json

# Manual hardware HDR / SDR control
.\nitshift.exe on
.\nitshift.exe off
.\nitshift.exe toggle

# Inspect active rules & whether a rule matches a currently running game
.\nitshift.exe list

# Write default config to %USERPROFILE%\.config\nitshift\config.json
.\nitshift.exe init

# Run background process watcher (single-instance mutex enforced)
.\nitshift.exe watch
```

Running `.\nitshift.exe watch` without `--config` reads `%USERPROFILE%\.config\nitshift\config.json` (and hot-reloads it on modification) or falls back to the built-in defaults if no file exists yet.

---

## Curated Game Lists (SDR Denylist & HDR Allowlist)

Below is the public default list shipped in [`config.example.json`](config.example.json).  
`hdr_allowlist` always takes precedence over `sdr_denylist` if an executable appears in both. Matching is case-insensitive on executable filename.

### SDR Denylist *(Auto-switch Windows HDR -> Hardware SDR)*

UI-heavy MMOs, strategy, colony/factory builders, and 2D/stylized games that typically look cleaner, sharper, and easier on OLED UI elements in native SDR:

| Game | Platform / Store | Executable(s) |
| :--- | :--- | :--- |
| World of Warcraft (Retail & Classic / Forever) | Battle.net | `WoW.exe`, `WowClassic.exe`, `WowB.exe` |
| Warcraft III: Reforged | Battle.net | `Warcraft III.exe` |
| EVE Online | Steam / Standalone | `exefile.exe` |
| X4: Foundations | Steam | `X4.exe` |
| Dyson Sphere Program | Steam | `DSPGAME.exe` |
| shapez 2 | Steam | `shapez 2.exe` |
| Against the Storm | Steam | `Against the Storm.exe` |
| The Crust | Steam | `TheCrust-Win64-Shipping.exe` |
| Bloons TD 6 | Steam | `BloonsTD6.exe` |
| PEAK | Steam | `PEAK.exe` |
| Sid Meier's Civilization VI | Epic Games | `CivilizationVI.exe`, `CivilizationVI_DX12.exe` |
| Frostpunk | Epic Games | `Frostpunk.exe` |
| Aven Colony | Epic Games | `AvenColony.exe`, `AvenColony-Win64-Shipping.exe` |
| Rayman Legends | Ubisoft Connect | `Rayman Legends.exe` |

### HDR Allowlist *(Explicitly Kept in HDR)*

Verified native-HDR titles that stay in Windows HDR (and never get dropped to SDR even if accidentally listed in `sdr_denylist`):

| Game | Platform / Store | Executable |
| :--- | :--- | :--- |
| Cyberpunk 2077 | Steam | `Cyberpunk2077.exe` |
| DOOM Eternal | Xbox / PC Game Pass | `DOOMEternalx64vk.exe` |
| Death Stranding | Epic Games | `DeathStranding.exe` |
| Marvel's Guardians of the Galaxy | Epic Games | `gotg.exe` |
| Ghostwire: Tokyo | Epic Games | `GWT.exe` |
| No Man's Sky | Xbox / PC Game Pass | `NMS.exe` |
| Red Dead Redemption 2 | Steam | `RDR2.exe` |
| EVERSPACE 2 | Steam | `ES2-Win64-Shipping.exe` |

### SDR-Only 3D Games Left in HDR *(RTX HDR Candidates)*

Unlisted games stay in whatever display mode you are already using (HDR by default), allowing **NVIDIA RTX HDR** (with Windows Auto HDR disabled) to enhance atmospheric 3D titles such as *Batman: Arkham Knight*, *Ghostrunner*, *Journey*, *A Plague Tale: Innocence*, *The Outer Worlds*, *Fortnite*, and *Trackmania*. Move any title into `sdr_denylist` at any time if you prefer raw SDR for it.

---

## Configuration

Copy [`config.example.json`](config.example.json) to `%USERPROFILE%\.config\nitshift\config.json` (or run `nitshift init`):

```json
{
  "poll_interval_ms": 1500,
  "restore_delay_ms": 2500,
  "sdr_denylist": [
    "WoW.exe",
    "WowClassic.exe"
  ],
  "hdr_allowlist": [
    "DOOMEternalx64vk.exe",
    "DeathStranding.exe"
  ],
  "osd_hook": {
    "enabled": false,
    "ahk_title_contains": "komorebi.ahk",
    "message_id": 32772
  }
}
```

- `poll_interval_ms`: How often `watch` scans running process names (minimum `250`, default `1500`).
- `restore_delay_ms`: Delay after the last denylisted process closes before restoring HDR (`2500` prevents double-switching across quick game restarts).
- `osd_hook`: Optional Win32 `PostMessageW` notification to an AutoHotkey v2 window (`wParam`: `1` = Game SDR, `2` = HDR Restored, `3` = Manual HDR On, `4` = Manual SDR Off).

---

## OLED Companion Tips (Windows 11)

1. Run the official Microsoft Store **Windows HDR Calibration** app once so Windows builds an accurate `.icm` peak-luminance profile for your panel.
2. Disable **Windows Auto HDR** (`Settings → System → Display → Graphics`) if you use **NVIDIA RTX HDR** so they don't conflict on non-denylisted 3D games.
3. Add a shortcut or Windows Startup entry for `nitshift.exe watch` to start it silently in the background on login.

---

## License

[MIT](LICENSE)
