# La fusion d'un fichier est un transfert depuis ce fichier

Status: accepted.
See also: ADR-0102 (un transfert est un export fusionné par l'import natif), ADR-0007 (rien
n'est enregistré côté destinataire), ADR-0096 (dossier surveillé),
`pkg/blunderdb/database/db_merge_file.go`.

## Context

Le bureau fusionnait un fichier `.db` par `Database.CommitImportDatabase` : tout le fichier,
sans choix, après un aperçu. Le panneau « Autres bases » copie d'une base ouverte à une autre
par `Database.TransferTo` (ADR-0102), famille par famille. Deux gestes voisins — faire entrer
une autre bibliothèque dans la sienne — avaient deux moteurs, et le premier n'offrait aucun
des choix du second. L'utilisateur a demandé (#1062) que la fusion passe par le transfert,
avec ses familles, depuis le panneau.

## Decision

1. **Fusionner un fichier, c'est le transférer depuis ce fichier vers la base active.**
   `Database.MergeFile(ctx, path, opts)` lit le fichier à travers un instantané
   (`VACUUM INTO` dans un dossier de travail), l'ouvre comme une bibliothèque — la migration
   d'un fichier plus ancien porte sur l'instantané — puis appelle `TransferTo` vers la base
   active. Le fichier n'est jamais écrit. Un `.dbx` est d'abord ouvert par son mot de passe
   (`OpenProtectedCopy`), comme à l'ouverture.
2. **Les familles sont celles du transfert**, avec une famille de plus : `filters`, la
   bibliothèque de filtres. `ingest.DBImporter.Filters` la fusionne (un filtre se reconnaît à
   son nom ; un homonyme garde sa commande) ; seul un transfert qui la demande la lit, de sorte
   que l'import d'un fichier reçu, au serveur ou par le dossier surveillé, n'en prend rien.
   Ceci amende le point 6 de l'ADR-0102 pour les filtres ; la CLI les offre par
   `transfer --filters`, et `TestTransferFamilies_AreTheTransferFlags` garde les deux sens.
3. **Les défauts diffèrent selon le geste.** `WholeLibraryTransfer` (base → base) laisse les
   filtres ; `WholeFileMerge` (fichier → base) les emporte. `TransferFamily.MergeDefault` le
   dit au tiroir des familles du bureau.
4. **L'historique de révision Anki n'est pas une famille.** Ni l'ancienne fusion ni l'import
   natif ne l'écrivent : un paquet arrive neuf, ou garde le calendrier du paquet homonyme du
   destinataire (`ingest.MergeDecks`). L'emporter demanderait d'écrire l'état des cartes et
   leur journal par le contrat de stockage, sur les deux moteurs ; une famille cochée qui ne
   ferait rien serait un mensonge.
5. **`CommitImportDatabase` reste** pour le dossier surveillé (ADR-0096), le serveur
   (`/v1/imports.db`, plafond `CommitImportDatabaseCapped`) et `import --type database` :
   des chemins sans tiroir, qui fusionnent tout le fichier.
6. **La fusion par transfert ne perd rien de ce qu'écrivait l'ancienne** sous ses défauts :
   `TestMergeFile_CarriesWhatTheFormerMergeCarried` fusionne une même base riche (match et
   analyses, tournoi, commentaires, collection, leçon, paquet, filtre) par les deux chemins et
   exige, famille par famille, que chaque ligne de l'ancienne soit dans la nouvelle.

## Consequences

- Le bureau n'a plus d'icônes Fusionner et Exporter : `CTRL-MAJ-I`, `CTRL-MAJ-S`, `:idb` et
  `:edb` ouvrent le panneau « Autres bases », où *De : Fichier…* lance la fusion et
  *Vers : Fichier…* la modale d'export.
- La fusion d'un fichier compte comme un import de la base active (annulation par
  `CancelImport`, tâche listée) ; le cadenas d'un groupe, qui refuse les copies entrantes, ne
  la refuse pas, comme il ne refusait pas l'ancienne.
- Le coût est un instantané de plus que l'ancienne fusion : le prix d'une seule règle de
  sélection pour les deux gestes.
