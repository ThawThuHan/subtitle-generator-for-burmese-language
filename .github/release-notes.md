Makes Burmese subtitles for English, Chinese and Japanese videos, on your own computer, plus
subtitles in the video's own language.

## Which file to download

- **Mac** with Apple silicon (M1 or newer), macOS 13.3 or newer: `ThawBurmeseSub-…-macos-arm64.dmg`
- **Windows** 10 or 11, 64-bit: `ThawBurmeseSub-…-windows-x64-setup.exe`

Everything the app needs comes with it except the AI models. On first start the app offers to
download them: 575 MB for speech recognition, plus 7.9 GB if you want offline translation.

## Installing on a Mac

1. Open the DMG and drag **ThawBurmeseSub** into **Applications**.
2. Open it. Because the app is not from the App Store or signed by Apple, macOS blocks it the
   first time:
   - **macOS 15 or newer:** click **Done** in the warning, then open **System Settings →
     Privacy & Security**, scroll down to "ThawBurmeseSub was blocked" and click **Open Anyway**.
   - **macOS 13 or 14:** right-click the app in Applications, choose **Open**, then **Open** again.

   You only do this once.

If macOS still refuses to open the app, or says a part of it ("ffmpeg", "whisper-cli",
"llama-server") cannot be opened, run this once in Terminal and open the app again:

```
xattr -cr /Applications/ThawBurmeseSub.app
```

## Installing on Windows

Run the setup file. If Windows says "Windows protected your PC", click **More info → Run anyway**.

The app uses your graphics card when its driver supports Vulkan (most cards from the last ten
years), and the processor otherwise, which is slower.

## Online translation (Claude)

Optional. It needs Claude Code installed and signed in on the same computer; the app shows
whether it found it.
