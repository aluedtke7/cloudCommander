# App icon

The SVG files are the sources of the app icon. After changing one, render the PNG files again (needs `rsvg-convert`
from librsvg) and run `wails3 task common:generate:icons`:

```bash
for style in glass flat neon; do rsvg-convert -w 512 build/icons/$style.svg -o frontend/src/icons/$style.png; done
rsvg-convert -w 1024 build/icons/glass.svg -o build/appicon.png
rsvg-convert -w 1024 build/icons/glass-full.svg -o build/appicon.icon/Assets/glass.png
```

`glass-full.svg` has no rounded corners, macOS 26 and newer cut the shape themselves.
