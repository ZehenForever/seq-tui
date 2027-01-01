# SpielEngine Quest in a terminal

SpielEngine Quest (SEQ) is a small, free, old-school MMO. You make a character, take on work around the town of Thornwick, fight, trade and talk with other people. You can play it in a web browser or in a terminal, and it's the same world in both.

**The easiest way to play is in your browser:** open https://seq.spielengine.com and sign in. There is nothing to install.

This page holds ready-made downloads of the terminal version, for Mac and Linux. They are under **Releases**, on the right. The source of the terminal version is here, under the GNU GPL, version 3. The server and the game's world are not public. We don't take code from others, but we'd like to hear about bugs and ideas.

SEQ is in alpha. It's early, so some things will change, and sometimes something will break. Thanks for playing now, and tell us what you think.

## On a Mac

1. Download `seq-tui-v0.1.1-darwin-arm64.tar.gz` if your Mac has Apple silicon (M1 or later), or `seq-tui-v0.1.1-darwin-amd64.tar.gz` if it has an Intel chip. Open Terminal, go to the folder it is in and unpack it:

   ```
   cd ~/Downloads
   tar -xzf seq-tui-v0.1.1-darwin-arm64.tar.gz
   ```

2. The program is not signed by Apple, so your Mac blocks it at first. Allow it once:

   ```
   xattr -d com.apple.quarantine seq-tui-v0.1.1-darwin-arm64/seq-tui
   ```

   If it says "No such xattr", that is fine: there was nothing to allow.

3. Start it:

   ```
   ./seq-tui-v0.1.1-darwin-arm64/seq-tui
   ```

   The first time, it opens your browser to sign in, and shows a code. Check that the page shows the same code, and choose **Approve**. Then pick a character, or make a new one. After that, the program remembers you.

For an Intel Mac, put `amd64` in place of `arm64` in each line.

## On Linux

1. Download `seq-tui-v0.1.1-linux-amd64.tar.gz` for most PCs, or `seq-tui-v0.1.1-linux-arm64.tar.gz` for a 64-bit ARM computer. Unpack it:

   ```
   tar -xzf seq-tui-v0.1.1-linux-amd64.tar.gz
   ```

2. Start it:

   ```
   ./seq-tui-v0.1.1-linux-amd64/seq-tui
   ```

   The first time, it shows an address and a code, and tries to open your browser. Open the address, check that the page shows the same code, and choose **Approve**. Then pick a character, or make a new one. After that, the program remembers you.

## Checking the download

Each release has a file called `SHA256SUMS`. Download it to the same folder and run this there. Each file you downloaded should say `OK`:

```
shasum -a 256 -c SHA256SUMS --ignore-missing     # on a Mac
sha256sum -c SHA256SUMS --ignore-missing         # on Linux
```

Each download also holds `THIRD-PARTY-NOTICES.txt`, the licences of the open-source code the program is built with.

## Building it yourself

The downloads are built from the source here, with Go 1.27.5. You can build the same programs and check that they are the same, byte for byte. With Go installed (1.21 or later fetches 1.27.5 for the build by itself), in a copy of this repository at the release's commit:

```
make release VERSION=v0.1.1
```

This makes the four programs in `dist/`, one folder per download. Each should be the same as the `seq-tui` in the download of the same name:

```
shasum -a 256 dist/seq-tui-v0.1.1-darwin-arm64/seq-tui seq-tui-v0.1.1-darwin-arm64/seq-tui
```

The two sums should be the same (`sha256sum` on Linux). `make build` builds the program for your own computer, and `make test` runs the tests.

## Licence

The terminal version's source is under the GNU General Public License, version 3 (`LICENSE`). The game's name, its logo and its world are not under it. The copy of bubbletea in `third_party/bubbletea` keeps its own licence.

## Found a bug?

Type `/bug` in the game and say what went wrong, for example `/bug the ferry sign has a typo`. It works in the terminal and in the browser. Or tell us on Discord: https://discord.gg/bshkPp93Gr
