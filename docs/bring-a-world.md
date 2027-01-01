# Bring your world

Go on playing a world of Minecraft: Java Edition on a new server: from single player, from Aternos, or from an old server.
Under *Create server*, choose **Paper** or **Vanilla**, and then *Choose a zip* at the top of the page.

**Bring a copy, and keep your own world.** Gapura first shows what is in the zip. Nothing is created until you agree. The server gets the same version of Minecraft as the world, because opening
it in a newer one converts it for good.

## Get the zip

**Single player.** In the game: *Singleplayer*, select the world, *Edit*, *Make Backup*. Then *Open Backups Folder* shows the zip. These are the steps of
Mojang's help pages on [saving](https://help.minecraft.net/hc/en-us/articles/40360913915021) and
[finding](https://help.minecraft.net/hc/en-us/articles/40421138930829) a backup.

**Aternos.** Open [Worlds](https://aternos.org/worlds/), select the world and press *Download*
([their help page](https://support.aternos.org/en/1067-download-your-world)). If the server ran Spigot, or Paper before 26.1, its Nether and End are worlds
of their own: [merge them](https://support.aternos.org/en/1105-merge-the-nether-and-the-end-into-one-world-folder) first, or only the Overworld is in the zip.
The preview says which dimensions it found.

**An old server.** Stop it. Pack `world`, and `world_nether` and `world_the_end` if they are there, into one zip. The folder of the whole server works too:
Gapura takes only the world out of it.

## What comes along

| | |
|---|---|
| Buildings, chests, animals, all three dimensions, seed, spawn | yes |
| Inventories and places of players | with the same accounts, see below |
| Data packs | yes, after you ticked that you trust them: they run commands in the game |
| Difficulty, game mode of new players | proposed on the page, where you can change them |
| Plugins, mods, `server.properties`, operators, the list of invited players | no |

**Inventories.** A server knows players by an id. With *Check Minecraft accounts* on, it belongs to the account; with it off, it is made from the name. So
people keep their things when the old and the new server do it the same way. Single player uses the account you are signed in with. The preview counts how many saved
players should get their things back when they join with the same account. It can only tell that from their ids, and Gapura does not convert the
others. To be sure, people put what matters into a chest before you pack the world.

## What does not work

- **Worlds that need mods.** Every block and item of a mod would be gone for good, so Gapura refuses them where it finds traces of mods, and asks you when a world was
  only opened with a mod loader, for example for Sodium. It does not recognise every one: if you played with mods that add blocks or items, do not bring the world.
- **Two copies of one dimension**, or one in a folder where its version of Minecraft does not look. Gapura says which folder it means instead of guessing. Folders that
  an update to 26.1 left are named under *Stays behind*.
- **Snapshots and pre-releases**, and worlds last opened before Minecraft 1.9.
- **Versions without a stable Paper.** Just after a release of Minecraft there is none for some weeks. Take Vanilla, or wait.
- **Several worlds in one zip**, other archives than zip, and Bedrock Edition.
- **Servers that exist already.** Use the file manager there, after a backup.

Limits: 64 GB unpacked, the disk limit of the server, and the room on the disk of the panel. All uploads together get half of what is free there, less 2 GB, and never
more than 16 GB for one zip; your quota counts too. One world is brought at a time, others wait.

## If it breaks off

An upload that breaks off starts over; nothing of it is kept. Once the zip is there, it stays for a day, also when the panel restarts or you close the
page. If the world could not be brought, the unfinished server is deleted and the page says why, so you can try again without uploading.

Keep your own zip. Gapura deletes its copy when the server has the world.

If the panel was restored from a backup that was made while a world was brought over, a server can be locked with the words "It is not known whether the
world arrived". Usually Gapura asks the node and releases it by itself. Otherwise an admin looks at its files, and releases it on its page. Your server and its
backups are not touched.
