# Prompt pour une recherche approfondie (claude.ai, Research)

Copier le bloc ci-dessous tel quel.

---

Je développe un moteur de backgammon (réseau de neurones de type gnubg, recherche n-ply) qui évalue
les décisions de videau. Je veux remplacer l'efficacité de videau **fixe** du modèle de Janowski
(x ≈ 0,68 partout, comme gnubg ; gnubg prend 0,6 en bear-off) par quelque chose de plus juste, **en
match play comme en money (unlimited, Jacoby, beaver)**.

Exemple qui motive la question : course courte (pips 52 contre 59), match en 5 points, le joueur au trait mène 2-0
(3-away/5-away), 77,9 % de gains, aucun gammon. Mon moteur (x = 0,688) dit Double/Take, gnubg 3-ply
et 4-ply disent Double/Take de justesse, mais un rollout gnubg cubeful (12 960 parties) et XG Roller++
disent Double/Pass (prendre coûte 0,37 % de MWC). En money, sur la même position, tout le monde dit
Double/Take (rollout XG : ND +0,855, D/T +0,992).

Fais une recherche approfondie, en privilégiant les sources primaires (articles, thèses, code source,
documentation officielle, forums d'experts : bgonline.org, GammOnLine, rec.games.backgammon, Backgammon
Galaxy, Bkgm.com), et réponds aux questions suivantes en citant chaque source :

1. **État de l'art du videau sans coefficient fixe.**
   - Janowski (1993, « Take-points in money games ») et ses extensions au match play : comment x
     est-il défini et estimé ?
   - gnubg : comment choisit-il x (0,68 / 0,6), et que fait exactement son évaluation « cubeful n-ply » ?
   - XG (eXtreme Gammon) : que sait-on publiquement de sa méthode de videau (réseaux cubeful,
     « XG Roller », traitement des courses) ?
   - BGBlitz, Snowie, Jellyfish, Wildbg, Open Sage, puretd (github.com/alexstrehl/puretd) : réseaux qui
     sortent directement une équité avec videau, entrées du videau et du score, apprentissage.
2. **Efficacité variable.** Existe-t-il des travaux qui font dépendre x de la position (course/contact,
   pips, volatilité, timing, gammons) ou qui l'estiment par régression sur des rollouts ? Valeurs
   publiées par type de position.
3. **Match play.**
   - Comment modéliser le videau vivant près de la fin du match : cube mort, efficacité qui dépend du
     score, Crawford et post-Crawford, gammons libres, videau automatique ?
   - Réseaux entraînés avec les distances au but en entrée, ou par score.
   - Tables d'équité avec videau (MET cubeful, Kazaross, Rockwell-Kazaross) : comment elles intègrent
     l'efficacité.
4. **Courses.**
   - Tables exactes de bear-off à deux côtés **avec videau**, en money et en match : jusqu'à quelle taille sont-elles faisables ?
   - Méthodes de course (Keith, Trice, Kleinman, EPC) adaptées au match.
   - Quelle erreur commet un x fixe en course courte ?
5. **Recherche n-ply.** Comment les moteurs propagent-ils le videau dans l'arbre (décision de videau à
   chaque nœud, valeurs cubeful aux feuilles) ? Coût, élagage, et pourquoi 3-4 plis peuvent rester
   faux sur une décision de videau.
6. **Apprentissage.**
   - Self-play TD avec actions de videau, en money puis en match.
   - Distillation de rollouts cubeful.
   - Tailles de jeux de données, erreurs mesurées (mEMG, erreur de décision de videau) contre des
     rollouts de référence.
   - Bancs publics de positions de videau avec rollouts.

Pour finir : une **synthèse comparative** des approches (principe, précision publiée, coût
d'entraînement et d'inférence, applicabilité au match), puis une **recommandation** de chemin pour un
moteur existant de type gnubg, avec une première étape petite et mesurable. Sépare clairement ce qui
est établi par une source de ce qui est une inférence. Réponds en français.
