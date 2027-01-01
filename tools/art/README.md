make_stations.py drew the forge, anvil, stove and camp fire (grh2023-2026.png) from the
game's own stone, brick, log and steel pictures. Each strip is four animation frames.

make_ground.py paints the large seamless grounds (grass, dirt, sand, snow, stone, water,
lava) in assets/graphics/ground and writes data/ground.json. Needs numpy, Pillow and scipy.
ground_art.gd draws them by world position.

make_houses.py paints the doors, windows and shutters on the house fronts. Run it after
make_sprites.py; its starting pictures are in original/houses.
