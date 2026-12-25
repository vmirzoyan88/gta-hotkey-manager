# GTA VI Hotkey Manager

See the hotkeys of all your GTA VI PC mods in one list, find out which mods use the same key, and change them.

**[Download the latest version](../../releases/latest)** for Windows 10 or 11 (64-bit). Nothing to install.

- Lists every hotkey it can find across VODKA, ViceHook / VISE and BBC mods
- Warns when two mods use the same key
- Changes a key when you press the new one
- Accepts combos like Ctrl + K where the mod supports them, and tells you where it doesn't
- Shows your favorite hotkeys on top of the game with **Most Wanted**
- Undoes your last save, or puts every key back to how it was

## How to use it

1. Unzip the download and open `GTA VI Hotkey Manager.exe`.
2. Check that the folders it found are yours. If not, use **Change**, **Pick folder** or **Search this PC**.
3. Click **Change** next to a hotkey and press the new key.
4. Close the game and its launcher, then click **Save**.
5. Start the game.

Windows may say "unknown publisher", because the program isn't signed. The downloads are built by GitHub from the code here, and you can also build it yourself.

## Most Wanted

Click the star next to the hotkeys you use most. Then press **Ctrl + Shift + 7** in the game to see them, and press it again to hide them.

- The **Most Wanted** button changes that hotkey and switches between the large panel and the small list.
- Run the game in a window or borderless. Exclusive fullscreen can hide the list.
- With at least one favorite, the program stays near the clock after you close its window, so the hotkey keeps working. Right-click its icon to quit, or switch this off under **Most Wanted**.
- While the program runs, no other program gets the Most Wanted hotkey.

## What it changes on your PC

- Nothing, until you allow it. Favorites are kept in its own folder and never change a mod.
- When you save, only the key values in your mods' settings files. For some script mods, that is the key inside the script.
- Every file is copied first. Settings, favorites, history and backups are kept in `%LOCALAPPDATA%\GTA Hotkey Manager`.
- It doesn't go online. Its window is a local page shown with Microsoft Edge or Google Chrome.

To remove it, use **Revert everything** if you want your old keys back, then delete the .exe and that folder.

## What it supports

Kerosene, ViceHook, VISE, Modmee, Prone Restored, Gore VI, Brutal Fistfights VI, Homestead, Vice Speedometer, Menyoo, Superman, Agii's Euphoria, The Big W, Spider-Man Web Shooters and several BBC mods. Other mods show up if they keep their keys in a way it recognizes.

- Made and tested with VODKA. Larp and Victory have basic support: mod keys work, but keys built into the launcher aren't listed.
- Default keys can differ in other versions of a mod.
- Some keys are built into a mod, so they are shown but can't be changed.
- Controller buttons aren't covered.
- Updating a script mod puts its own keys back.

Is a mod missing or wrong? Open an issue with the mod's name and version, and the part of its settings file that holds the key.

## Build it yourself

Needs [Go](https://go.dev/dl/) 1.24 or newer, and `windres` (part of MinGW-w64) for the icon.

```
go test ./...
go run ./tools/icon
windres -i app.rc -o rsrc_windows_amd64.syso -O coff
go build -trimpath -ldflags "-s -w -H windowsgui" -o "GTA VI Hotkey Manager.exe" .
```

## License

[MIT](LICENSE). The font is [Archivo](https://github.com/Omnibus-Type/Archivo), under the [SIL Open Font License](fonts/OFL.txt). Not affiliated with Rockstar Games, Microsoft or the makers of these mods.
