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
   `Database.MergeFile(ctx, path, password, opts)` ouvre le fichier comme une bibliothèque
   puis appelle `TransferTo` vers la base active. Le fichier n'est jamais écrit :
   - à la version de schéma courante (ou plus récente), il est lu **là où il est**, en
     lecture seule (`mode=ro`), journal WAL compris, dans **une seule transaction de lecture**
     sur une seule connexion (`sqlite.Storage.ReadOneSnapshot`) : une autre instance qui
     écrit pendant la fusion ne change rien à ce qu'elle lit. Une base de 14 Go ne coûte
     aucune copie. Quand le dossier est accessible en écriture, SQLite peut y créer le `-shm`
     qu'exige la lecture du journal : c'est le seul fichier ajouté, et aucun octet du fichier
     ni de son `-wal` ne change ;
   - plus ancien, il est copié (`VACUUM INTO`) puis la copie est migrée ;
   - quand son dossier refuse le `-shm` qu'exige la lecture d'un `-wal` non vide — SQLite le
     dit « base en lecture seule », ou `SQLITE_CANTOPEN` quand le `-shm` manque et que le
     dossier n'est pas accessible en écriture (`sqlite.IsReadOnlyFolder`) —, le fichier et son
     journal sont copiés tels quels et la copie est lue ;
   - un `.dbx` est déchiffré avec son mot de passe, jamais par `OpenProtectedCopy` : celle-ci
     écrit une copie durable à côté du conteneur et rendrait un `.db` voisin périmé au lieu
     du contenu du `.dbx`.

   L'aperçu (`AnalyzeMergeFile`) ouvre le fichier exactement comme la fusion
   (`openMergeSource`), sans la transaction unique : il lit un jeu de lignes en en cherchant
   d'autres, ce qu'une connexion seule ne sert pas, et ne rend qu'une estimation. Il n'écrit
   donc pas plus le fichier que la fusion, et lit un dossier en lecture seule.
   `AnalyzeImportDatabase` et `CommitImportDatabase` gardent leur ouverture pour le dossier
   surveillé et le serveur.

   Tout fichier qu'écrit la fusion — copie, contenu déchiffré, fichier intermédiaire du
   transfert (`ingest.TransferBeforeCommitIn`) — va dans un dossier de travail **à côté de
   la base active**, sur le disque qui la porte : le dossier temporaire du système est souvent
   un tmpfs trop petit pour une bibliothèque. Ce dossier est effacé après succès, échec ou
   annulation ; il porte un verrou tant que la fusion court, et l'ouverture d'une
   bibliothèque efface à côté d'elle les dossiers `.blunderdb-merge-*` qu'aucune fusion ne
   verrouille (laissés par un plantage, avec une copie ou le clair d'un `.dbx`). Toute la
   fusion, dès l'ouverture du fichier, court sous l'import annulable de la base active :
   `CancelImport` interrompt la copie, la migration ou la fusion, et rien n'est validé. Le
   déchiffrement d'un `.dbx`, lui, ne s'interrompt pas en cours : l'annulation est vue avant
   et après lui.
2. **Les familles sont celles du transfert**, avec une famille de plus : `filters`, la
   bibliothèque de filtres. `ingest.DBImporter.Filters` la fusionne (un filtre se reconnaît à
   son nom ; un homonyme garde sa commande) ; seul un transfert qui la demande la lit, de sorte
   que l'import d'un fichier reçu, au serveur ou par le dossier surveillé, n'en prend rien.
   Un filtre dont la commande désigne des lignes par leur numéro (`like<n>`, `id<n>`,
   `ma<n>`, `tn<n>` : `searchquery.NamesRows`) n'est pas fusionné — ces numéros désignent
   d'autres lignes chez le destinataire — et le compte rendu dit combien
   (`Summary.FiltersLeftInFile`). Ceci amende le point 6 de l'ADR-0102 pour les filtres ; la CLI les offre par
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
   analyses, tournoi, commentaires, collection, leçon, paquet, filtre, drapeau, dessin, revue
   Anki) par les deux chemins dans une base qui en détient déjà une partie, et exige, famille
   par famille, les mêmes lignes, sans doublon ; la nouvelle y ajoute filtres et dessins, et
   n'écrit aucune métadonnée. Une analyse de la base active illisible est laissée telle quelle
   et comptée (`Summary.AnalysesSkipped`, `storage.ErrUndecodableAnalysis`), comme le faisait
   l'ancienne, au lieu de faire échouer la fusion ; le transfert et l'import NDJSON en
   profitent de même, sur les deux moteurs (`storagetest.CheckImportSkipsAnUnreadableAnalysis`),
   et le serveur la renvoie en conflit que `storage/remote` nomme de cette sentinelle.

## Consequences

- Le bureau n'a plus d'icônes Fusionner et Exporter : `CTRL-MAJ-I`, `CTRL-MAJ-S`, `:idb` et
  `:edb` ouvrent le panneau « Autres bases », où *De : Fichier…* lance la fusion et
  *Vers : Fichier…* la modale d'export.
- La fusion d'un fichier compte comme un import de la base active (annulation par
  `CancelImport`, tâche listée) ; le cadenas d'un groupe, qui refuse les copies entrantes, ne
  la refuse pas, comme il ne refusait pas l'ancienne.
- Le coût, face à l'ancienne fusion, est le fichier intermédiaire du transfert, écrit à côté
  de la base active : le prix d'une seule règle de sélection pour les deux gestes. Une base
  plus ancienne coûte en plus sa copie, qu'exige sa migration.
