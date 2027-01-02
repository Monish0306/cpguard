# Phase 4: replay guard (no sandbox yet)
- Good change: committed in 3 of 3 regions.
- Bug A: canary only, 2 restarts, reverted to LKG, rolled back.
- Bug B: canary only, 2 restarts under traffic, reverted to LKG, rolled back.
- Regions B and C: 0 restarts for both bugs.
