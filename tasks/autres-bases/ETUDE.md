# Rassembler fusion, export de base et panneau Autres bases — étude (#1062, étapes 1 et 2)

Étude seule : aucun code. L'étape 3 (décision, ADR éventuel, découpage) revient à l'utilisateur ;
les questions sont en fin de fichier.

## 0. Méthode de comptage

- **clic** : un clic souris (un survol qui ouvre un sous-menu compte pour un clic) ; une
  **touche** est un raccourci clavier, comptée à part.
- **défilement** : un défilement nécessaire pour atteindre la commande, panneau du bas à sa
  hauteur par défaut, deux bases ouvertes dont la position a analyse, commentaires et voisins.
- **changement de fenêtre** : ouverture d'une modale, d'un sélecteur de fichiers système, ou
  bascule du groupe de bibliothèque actif (le contexte d'écran change).
- La navigation dans le sélecteur système (dossiers, nom tapé) n'est pas comptée : elle est la même
  avant et après chaque fois qu'un fichier est en jeu.
- Les comptes AVANT sont lus dans le code de `main` (b34018bcc) ; les comptes APRÈS sont ceux des
  maquettes ci-dessous.

## 1. Inventaire des chemins actuels

### 1.1 Interface

| Chemin | Entrées | Quoi | Options | Backend |
|---|---|---|---|---|
| **Fusionner une base** | icône barre d'outils ; `CTRL-MAJ-I` ; commande `:idb` / `import_db` ; dépôt d'un `.db` (dialogue Ouvrir / Fusionner) ; dossier surveillé (`.db` fusionnés en fond, ADR-0096) | tout le fichier source dans la base active | **aucune** : aperçu (à ajouter / à fusionner / ignorées / matchs / déjà connus) puis Valider | `AnalyzeImportDatabase` + `CommitImportDatabase` (`database/db_import_db.go`) |
| **Exporter la base** | icône barre d'outils ; `CTRL-MAJ-S` ; `:edb` / `export_db` | la liste affichée (résultat de recherche) ou toute la bibliothèque ; toujours vers un **nouveau fichier** | portée Liste / Bibliothèque (seulement si une liste est affichée) ; synchro incrémentale vers un dossier ; analyses, coups joués, commentaires ; matchs (sélection par liste), transcriptions, alias ; tournois ; collections (+ leurs positions) ; leçons ; paquets Anki (+ historique) ; filtres ; utilisateur, description, date (`issuance.CarriedMetadataKeys`) ; filigrane + note (ADR-0007) ; mot de passe (`.dbx`) | `PlanExport` / `PlanExportIDs` (aperçu), `StartExportDatabase` → `Database.ExportDatabase` |
| **Panneau Autres bases** (`CTRL-MAJ-A`) | onglet du panneau du bas | pour la position affichée, par autre base **ouverte** : présente / absente / autre analyse, analyse, commentaires signés, matchs qui l'ont jouée, voisins ; *Copier vers …* / *Récupérer depuis …* ; idem pour le match / tournoi / collection / leçon sélectionné | aucune : la copie emporte analyses, commentaires, coups joués ; une collection ses positions ; un match sa transcription | `CopyPositionToGroup` → `database.CopyPosition` ; `TransferToGroup` → `Database.TransferTo` (ADR-0102) ; `ElsewhereObjectInGroups` (ADR-0103) |
| **Lot** (bas du panneau) | `MAJ-B` (position affichée) ; menu contextuel *Envoyer › Ajouter au lot* (position, match, tournoi, collection, leçon, paquet Anki) ; glisser une ligne sur le lot | lignes de plusieurs bases, copiées en une fois vers la base choisie | base d'arrivée (liste déroulante) ; impression des positions du lot | `TransferToGroup` |
| **Menu contextuel *Envoyer*** | clic droit sur la position, un match (panneau Matchs ou détail d'un tournoi), un tournoi, une collection, une position de collection, une leçon (barre de lecture, éditeur), un paquet Anki | *Copier vers B* (une entrée par autre base ouverte) | familles par défaut ; envoie la multi-sélection des matchs et des positions d'une collection (pas de multi-sélection des tournois ni des collections) | `TransferToGroup` / `CopyPositionToGroup` |
| **Glisser vers un groupe** | ligne glissée sur l'en-tête d'un autre groupe ou sur un volet d'écran partagé (position, match, tournoi, collection, leçon) | une ligne | aucune | idem, avec *Annuler* (`UndoPositionCopy`) ; une copie de leçon ne s'annule pas |
| **Cadenas** d'un en-tête | clic | interdit toute copie entrante (pas les imports) | — | `SetLibraryGroupLocked` (mémoire du bureau) |
| **Nouvelle base** | `CTRL-N`, icône | base vierge **qui remplace** la bibliothèque du groupe actif | — | `RecreateDatabase` |
| **Ouvrir dans un nouveau groupe** | `CTRL-MAJ-O`, bouton *Ouvrir une base pour échanger* du panneau vide | ouvre B ; **B devient le groupe actif** | — | `openInNewGroup` |

### 1.2 CLI (`internal/cli/cli.go`)

| Commande | Équivalent interface | Options |
|---|---|---|
| `import --type database --file B.db` | Fusionner | `--format` ; plafond serveur `CommitImportDatabaseCapped` |
| `export --type database\|matches\|positions\|mat` | Exporter | familles (`--analysis --comments --played-moves --matches --transcriptions --aliases --collections --tournaments --decks --lessons --filters --anki-history`), listes d'ids (`--collection-ids --match-ids --tournament-ids --deck-ids --lesson-ids`), `--provenance=false`, `--incremental --sync-cursor`, `--plan --plan-ids --limit --offset`, `--watermark --watermark-note --password` |
| `transfer --from A --to B` | lot, *Copier vers*, glisser | mêmes familles et listes d'ids ; `--to` est **créée si absente** |
| `elsewhere --other B --position\|--zobrist\|--match…` | panneau Autres bases (lecture) | — |
| `create` | Nouvelle base | — |

### 1.3 Serveur

`/v1/imports.db` (+ `imports.dbAnalyze`) = Fusionner ; `/v1/exports.sqlite` (+ plan) = Exporter ;
`across.transferPull` (tirée par le locataire qui reçoit) = transfer ; `across.positionElsewhere`,
`across.objectElsewhere` = lecture du panneau.

## 2. Recoupements

1. **Trois moteurs pour un même geste.** Le transfert est déjà « l'export fusionné par l'import
   natif » (ADR-0102) : base → base, fichier → base et base → fichier partagent `ExportOptions` et
   l'import natif. Seule la fusion d'un fichier passe par son propre chemin
   (`CommitImportDatabase`), sans sélection.
2. **Exporter tout vers un fichier = créer une base remplie.** L'export écrit toujours un fichier
   neuf : c'est déjà « créer une base puis y exporter », sauf qu'elle n'est pas ouverte ensuite.
   `transfer --to` (CLI) crée aussi la destination absente.
3. **Les familles d'options sont les mêmes** dans la modale d'export, `export`, `transfer` et
   `/v1/exports.sqlite` ; l'interface ne les offre qu'à l'export vers un fichier.
4. **Quatre entrées pour copier une position** vers une base ouverte : bouton du panneau, lot,
   menu *Envoyer*, glisser. Elles convergent sur `TransferToGroup` ; c'est sain, mais aucune ne
   prend « la liste affichée ».
5. **Le dépôt d'un `.db`** propose Ouvrir / Fusionner, la barre d'outils Fusionner seul : deux
   portes vers la même fusion.

## 3. Manques

| # | Manque | Constat dans le code |
|---|---|---|
| M1 | Envoyer **la liste affichée** (résultat de recherche) vers une base **ouverte** | seul l'export vers un fichier prend `listedIds()` ; vers B il faut fichier puis fusion |
| M2 | Envoyer **toute la base** vers une base ouverte | le lot ne prend pas une bibliothèque entière ; il faut fusionner le fichier de A depuis B |
| M3 | **Créer une base vierge sans quitter A** | `CTRL-N` remplace A dans son groupe ; `CTRL-MAJ-O` ne crée pas ; pas de « nouvelle base dans un nouveau groupe » |
| M4 | Fusionner **une partie** d'un fichier | `CommitImportDatabase` prend tout ; `transfer --from fichier` sait choisir, l'interface non |
| M5 | Choisir les **familles** d'une copie base → base | `TransferToGroup` fixe tout (analyses, commentaires, coups joués) |
| M6 | **Comptes non cliquables** | aperçu de fusion (à ajouter / à fusionner / ignorées / matchs) ; modale d'export : commentaires, tournois, collections, leçons, paquets, filtres, transcriptions, alias (seuls positions et matchs ouvrent ce qu'ils comptent) ; le titre du lot `Lot (n)` ne s'ouvre pas en liste |
| M7 | Le menu *Envoyer* **ignore la multi-sélection** des listes de matchs / tournois / collections | `sendContext(kind, id, label)` reçoit une seule ligne |
| M8 | **Parité CLI** de la portée « liste » | ni `export` ni `transfer` n'acceptent des ids de positions ou une requête de recherche |
| M9 | **Parité interface** de `--provenance=false` | exposé en CLI seulement |
| M10 | Le sélecteur de fusion filtre `*.db` | un `.dbx` ne s'y choisit pas (le dépôt et l'ouverture le savent) |
| M11 | Le lot est **en bas** du panneau | il faut défiler au-delà de chaque bloc de base (analyse, commentaires, matchs, vignettes 132×96) |

## 4. Menus : ce qui part, ce qui reste

| Entrée actuelle | Proposition |
|---|---|
| Icône *Fusionner une base* | disparaît de la barre d'outils ; `CTRL-MAJ-I` et `:idb` restent et ouvrent le panneau, *De : Fichier…* présélectionné |
| Icône *Exporter la base* | disparaît ; `CTRL-MAJ-S` et `:edb` restent et ouvrent le panneau, *Vers : Fichier…*, portée déduite de la liste affichée |
| Dépôt d'un `.db` | reste (Ouvrir / Fusionner) : geste de fichier, pas de panneau |
| Dossier surveillé, synchro incrémentale | restent hors panneau (ADR-0096) : ce n'est pas un échange ponctuel |
| Menu *Envoyer*, glisser, `MAJ-B`, cadenas | restent : raccourcis vers le même transfert |
| `CTRL-N` | reste (remplacer la base du groupe) ; la base vierge « à côté » naît dans le panneau |

## 5. Maquettes

Le panneau vit dans la barre du bas : il est **large et bas**. Toutes les variantes gardent la
lecture actuelle (présence, analyse, commentaires, matchs, voisins) ; elles diffèrent par la place
de l'échange. `[ ]` bouton, `▾` liste, `(n)` compte cliquable qui ouvre ce qu'il compte.

### V1 — Blocs enrichis (changement minimal)

```
┌ Autres bases ──────────────────────────────────────────────────────────────────────────┐
│ [Ouvrir…] [Nouvelle base…] [Fusionner un fichier…] [Exporter vers un fichier…]          │
│ ┃● club.db   présente  [Ouvrir]                                                         │
│ ┃  [Copier vers club] [Récupérer depuis club]  [→ liste (42)] [→ tout (12 380)] [← tout (8 911)] │
│ ┃  ▸ Analyse  ▸ Commentaires (2)  ▸ Matchs (3)  ▸ Voisins (5)                           │
│ ┃● cours.db  absente                                                                    │
│ ┃  [Copier vers cours] [→ liste (42)] [→ tout (12 380)] [← tout (640)]                  │
│ ── Lot (3) ── [Vider] [Imprimer]   vers [club ▾] [Copier dans club]                      │
└────────────────────────────────────────────────────────────────────────────────────────┘
```

Les quatre boutons du haut ouvrent les modales actuelles. Aucune option de familles base → base.

### V2 — Barre d'échange « Quoi → Vers » (recommandée)

```
┌ Autres bases ──────────────────────────────────────────────────────────────────────────┐
│ Quoi (•Position) (○Liste 42) (○Lot 3) (○Tout 12 380)   De [ici ▾]  →  Vers [club ▾]    │
│      [Familles ▸]  ajoute 37 · déjà là 5                                     [Copier]  │
│ ─────────────────────────────────────────────────────────────────────────────────────── │
│ ● club.db   présente   autre analyse   [→] [←] [Ouvrir]     ▸ Analyse ▸ Comm. (2) ▸ Matchs (3) │
│ ● cours.db  absente                    [→]                  ▸ Voisins (5)                │
│ [+ Ouvrir…] [+ Nouvelle base…]                                                          │
└────────────────────────────────────────────────────────────────────────────────────────┘
 Vers ▾ : club · cours · Nouvelle base… · Fichier…        De ▾ : ici · club · cours · Fichier…
 Familles ▸ (tiroir, une ligne) :
 [x] Analyses [x] Coups joués [x] Commentaires (14) [x] Matchs (6) [x] Transcriptions (2)
 [x] Alias (3) [ ] Tournois (0) [x] Collections (1) [ ] Leçons [ ] Anki [ ] Filtres
```

- Une base par ligne, couleur de son groupe ; `[→]` / `[←]` copient la position affichée
  (les boutons actuels) ; le détail se déplie à la demande.
- *Quoi* porte les comptes : chacun ouvre sa liste (positions de la liste, du lot, de la base).
- L'aperçu (`ajoute 37 · déjà là 5`) est le plan de l'export appliqué à la destination ; chaque
  nombre ouvre ses positions.
- *Vers : Fichier…* ouvre la modale d'export actuelle, pré-remplie (portée, familles) : filigrane,
  mot de passe, métadonnées et synchro incrémentale ne servent qu'à un fichier qui part.
- *Vers : Nouvelle base…* : sélecteur de nom, la base est créée, remplie, ouverte dans un nouveau
  groupe ; la base active reste active. *Quoi : Rien* n'existe pas : la base vierge est
  `[+ Nouvelle base…]`.
- *De : Fichier…* : la fusion ; *Quoi* passe à *Tout*, les familles restent offertes.
- Le lot garde son contenu dans *Quoi : Lot (3)* ; sa liste se déplie sous la barre.
- Une seule base ouverte : la barre reste (Vers : Nouvelle base… / Fichier…, De : Fichier…), la
  liste des bases dit `[+ Ouvrir…]`.

### V3 — Trois onglets internes

```
┌ Autres bases ── [Position] [Échanges] [Lot (3)] ───────────────────────────────────────┐
│ Échanges                                                                                │
│  ● club.db (ouverte)   [→ liste (42)] [→ tout] [← tout]                                 │
│  ● cours.db (ouverte)  [→ liste (42)] [→ tout] [← tout]                                 │
│  ○ Fichier…            [← fusionner…] [→ exporter…]                                     │
│  ○ Nouvelle base…      [→ liste (42)] [→ tout] [vierge]                                 │
│  Familles : [x] Analyses [x] Commentaires … (comme V2)                                  │
└────────────────────────────────────────────────────────────────────────────────────────┘
```

*Position* est le panneau actuel sans le lot ; *Lot* est le lot actuel. Une matrice
destination × portée : explicite, mais un clic de plus pour changer d'onglet, et la position
affichée sort de la vue pendant l'échange.

## 6. Comptes par tâche (clics · défilements · changements de fenêtre)

Panneau déjà affiché sauf mention ; « +1 t » = une touche.

| Tâche | AVANT (chemin le plus court) | V1 | V2 | V3 |
|---|---|---|---|---|
| **T1a** Fusionner un fichier fermé B dans A | icône Fusionner → sélecteur → Valider → Fermer : **4 · 0 · 2** | [Fusionner un fichier…] puis idem : 4 · 0 · 2 | De ▾ Fichier… (2) → sélecteur (1) → Copier (1) : **4 · 0 · 1** (aperçu dans la barre, compte rendu en barre d'état) | onglet (1) + [← fusionner…] (1) + sélecteur (1) + Copier (1) : 4 · 0 · 1 |
| **T1b** Fusionner B déjà ouverte dans A | aucun chemin de panneau : comme T1a en retrouvant le fichier de B : **4 · 0 · 2** | [← tout] : **1 · 0–1 · 0** | Quoi Tout (1) + De ▾ club (2) + Copier (1) : **4 · 0 · 0** | onglet (1) + [← tout] (1) : 2 · 0 · 0 |
| **T2a** Exporter la liste affichée vers un fichier | `CTRL-MAJ-S` (+1 t) → modale → Exporter (1) → sélecteur (1) : **2 +1 t · 0 · 2** | [Exporter…] → idem : 3 · 0 · 2 | Quoi Liste (1) + Vers ▾ Fichier… (2) → modale pré-remplie, Exporter (1) → sélecteur (1) : **5 · 0 · 2** ; `CTRL-MAJ-S` garde 2 +1 t · 0 · 2 | onglet (1) + [→ exporter…] (1) + Exporter (1) + sélecteur (1) : 4 · 0 · 2 |
| **T2b** Envoyer la liste affichée à B ouverte | export fichier (2 +1 t · 0 · 2) + bascule sur B (1 · 0 · 1) + fusion (4 · 0 · 2) : **7 +1 t · 0 · 5** | [→ liste (42)] : **1 · 0–1 · 0** | Quoi Liste (1) + Vers ▾ club (2) + Copier (1) : **4 · 0 · 0** (3 si club est déjà la cible) | onglet (1) + [→ liste] (1) : 2 · 0 · 0 |
| **T3a** Exporter tout vers une nouvelle base et l'ouvrir | `CTRL-MAJ-S` → Exporter (1) → sélecteur (1), puis `CTRL-MAJ-O` → sélecteur (1) : **3 +2 t · 0 · 3**, et A n'est plus active | [Exporter…] + idem : 4 +1 t · 0 · 3 | Quoi Tout (1) + Vers ▾ Nouvelle base… (2) + sélecteur (1) + Copier (1) : **5 · 0 · 1**, A reste active | onglet (1) + [→ tout] Nouvelle base (1) + sélecteur (1) : 3 · 0 · 1 |
| **T3b** Créer une base vierge à côté de A | `CTRL-N` → sélecteur (1) [A fermée] + `CTRL-MAJ-O` → sélecteur A (1) + clic sur l'en-tête (1) : **3 +2 t · 0 · 3**, écran de A perdu | [Nouvelle base…] + sélecteur : 2 · 0 · 1 | [+ Nouvelle base…] (1) + sélecteur (1) : **2 · 0 · 1** | onglet (1) + [vierge] (1) + sélecteur (1) : 3 · 0 · 1 |
| **T4a** Envoyer 3 positions à B ouverte (bouton) | par position : défiler jusqu'au bloc de B (si B n'est pas la 1re) + *Copier vers B* : **3 · 0–3 · 0** | 3 · 0–3 · 0 | `[→]` sur la ligne de B, toujours à la même place : **3 · 0 · 0** | onglet Position (1) + 3 : 4 · 0–3 · 0 |
| **T4b** Envoyer 3 positions à B par le lot | `MAJ-B` ×3 + défiler jusqu'au lot (1) + choisir B (0–2) + Copier (1) : **1–3 +3 t · 1 · 0** | idem | `MAJ-B` ×3 + Quoi Lot (1) + Vers (0–2) + Copier (1) : **2–4 +3 t · 0 · 0** | onglet Lot (1) + Copier (1–3) : 2–4 +3 t · 0 · 0 |
| **T4c** Menu contextuel | clic droit + *Envoyer* + *Copier vers B*, par position : **9 · 0 · 0** | 9 · 0 · 0 | 9 · 0 · 0 (inchangé) | 9 · 0 · 0 |
| **T4d** B fermée | + `CTRL-MAJ-O` → sélecteur (1) + retour sur A (1) : **+2 +1 t · 0 · +2** | + [Ouvrir…] : +2 · 0 · +1 | Vers ▾ Fichier… n'ouvre pas B : + [+ Ouvrir…] (1) + sélecteur (1) : **+2 · 0 · +1**, A reste active | +2 · 0 · +1 |

Lecture : V1 gagne le plus de clics sur les échanges de base à base (un bouton par portée et par
base), mais multiplie les boutons (3 portées × 2 sens × n bases) sans offrir les familles. V2 garde
un geste unique (*Quoi → Vers → Copier*), coûte 1 à 3 clics de plus que V1 sur T1b / T2b, supprime
tous les défilements et le changement de groupe, et porte l'aperçu cliquable. V3 est entre les
deux et cache la position pendant l'échange.

## 7. Recommandation

**V2, avec la modale d'export conservée pour *Vers : Fichier…*.**

- Un seul geste couvre fusion, export, transfert et base vierge ; les comptes de *Quoi* et de
  l'aperçu sont des mécanismes cliquables, sans phrase explicative (feedback
  `ui_mecanismes_pas_prose`).
- Le moteur ne change pas : base → base et fichier → base passent par `Database.TransferTo`
  (ADR-0102), base → fichier par `Database.ExportDatabase`, l'aperçu par `PlanExport`. Positions
  écrites par l'import natif (Zobrist, `SavePosition`), métadonnées par la liste blanche, rien
  d'écrit côté destinataire : les invariants tiennent sans règle nouvelle.
- Le filigrane et le mot de passe restent l'affaire d'un fichier qui part (ADR-0007) ; une copie
  entre bases de travail n'en porte pas (ADR-0102).
- Parité : la portée *Liste* exige des ids de positions dans `export` et `transfer` (CLI) et dans
  `/v1/exports.sqlite` / `across.transferPull` (M8) — à faire avant l'interface.

## 8. Questions de décision (étape 3)

1. **Variante** : V2 (geste unique, +1 à 3 clics sur base → base) ou V1 (un bouton par portée,
   moins de clics, plus de boutons, pas de familles) ?
2. **Icônes de la barre d'outils** *Fusionner* et *Exporter* : les retirer (raccourcis et commandes
   ouvrent le panneau pré-rempli) ou les garder comme raccourcis ?
3. **Fusion d'un fichier** : passer à `TransferTo` depuis le fichier (sélection et familles
   offertes, comme `transfer --from`) ? Différence à trancher : la fusion actuelle emporte la
   bibliothèque de filtres et l'historique Anki, le transfert non. Si oui, ADR qui étend 0102 à la
   fusion ; `CommitImportDatabase` resterait pour le dossier surveillé et le serveur.
4. **Nouvelle base** : s'ouvre dans un nouveau groupe en laissant A active (proposé) ?
5. **Familles base → base** : offrir le tiroir (proposé) ou garder « tout » comme aujourd'hui ?
6. **Hors périmètre ou dedans** : multi-sélection du menu *Envoyer* (M7), `--provenance=false`
   dans l'interface (M9), `.dbx` dans le sélecteur de fusion (M10) ?
7. **Liste en CLI** : `--position-ids` (ids explicites) ou `--search <requête>` (la recherche
   rejouée côté source), ou les deux ?

## 9. Découpage proposé (une tranche = une branche, doc comprise)

| Tranche | Contenu | Doc |
|---|---|---|
| **T1 — Parité de la portée Liste** | ids de positions dans `ExportOptions` déjà présents (`PositionIDs`) exposés par `export` / `transfer` (`--position-ids` et/ou `--search`) et par le serveur ; test de contrat | `CLI_USAGE.md` (cli-doc-gen), `cli_import_export.rst`, `mode_headless.rst`, `.po` |
| **T2 — Barre d'échange base → base** | *Quoi* (Position / Liste / Lot / Tout) → *Vers* (bases ouvertes) → *Copier* ; aperçu par `PlanExport` ; comptes cliquables ; bases en lignes, détail repliable ; lot remonté | `manuel_interface.rst` (`vue_ailleurs`), `raccourcis.rst`, `.po` |
| **T3 — Nouvelle base** | *Vers : Nouvelle base…* et `[+ Nouvelle base…]` : création, remplissage, ouverture dans un nouveau groupe sans changer l'actif | idem |
| **T4 — Fichier dans le panneau** | *Vers : Fichier…* (modale d'export pré-remplie) ; *De : Fichier…* (fusion, selon la décision 3) ; comptes de l'aperçu de fusion et de la modale d'export cliquables (M6) ; `CTRL-MAJ-I` / `CTRL-MAJ-S` / `:idb` / `:edb` routés vers le panneau ; icônes selon la décision 2 | `guide_utilisateur.rst` (`guide_fusionner_base`), `manuel_partage.rst`, `cmd_mode.rst`, `raccourcis.rst`, `.po` |
| **T5 — Familles** (si décision 5) | tiroir de familles pour base → base, mêmes défauts que `transfer` | `manuel_interface.rst`, `.po` |

T1 est indépendante ; T2 précède T3 et T4 ; T5 se greffe sur T2. Le changement d'ordre des
onglets (branche `feat/panneaux-marge`) ne touche pas ces tranches.
