<p align="center"><img src="docs/brand/curveping-logo-light.png" alt="curveping" width="560"></p>

🌐 [English](README.md) · [简体中文](README.zh-CN.md) · [Español](README.es.md) · [العربية](README.ar.md) · **Français** · [Русский](README.ru.md)

> ### Un outil de latence réseau dans l'esprit de SmokePing.
> **Un seul paquet, SQLite intégré, interface Web — téléchargez, décompressez et lancez.**
>
> *🚫 Pas de Perl. Pas de RRDtool. Pas de serveur Web. Pas de fichiers de configuration.*

<br>

### ▶ [Essayez la démo en ligne (lecture seule, données simulées)](https://route66traffic66-star.github.io/curveping/)

<br>


<a href="https://route66traffic66-star.github.io/curveping/"><img alt="curveping — a SmokePing-like network latency tool. One binary, embedded SQLite, Web UI." src="docs/images/curveping-dashboard.png" width="1376"></a>



## Démarrage rapide

**Étape 1 — téléchargez et lancez-le** (Linux x86-64, une seule commande) :

```bash
mkdir -p ~/curveping && cd ~/curveping && curl -L https://github.com/route66traffic66-star/curveping/releases/download/v1.0.0/curveping-v1.0.0-linux-amd64.tar.gz | tar --no-same-owner -xz && ./cping
```

**Étape 2 — ouvrez-le.** Allez sur <https://localhost:8518>. Le certificat est
auto-signé, donc le navigateur avertit une fois : continuez malgré tout.
Une cible de démonstration (`www.google.com`) est déjà là, votre premier graphique
apparaît donc en moins d'une minute. Il n'y a pas encore de connexion —
toute personne qui peut atteindre le port peut regarder, ce qui convient
pour un premier essai. Le terminal affiche aussi les lignes exactes des
deux étapes suivantes, vous pouvez les copier depuis là.

**Étape 3 — définissez une connexion.** Arrêtez curveping (Ctrl-C) et
relancez-le avec un nom d'utilisateur et un mot de passe. Choisissez votre
propre mot de passe — `change-me` n'est qu'un exemple :

```bash
./cping user=admin passwd=change-me
```

**Étape 4 — ajoutez vos propres cibles.** Connectez-vous comme
administrateur, cliquez sur **✎ targets**, ajoutez les vôtres. Un
administrateur connecté peut toujours modifier les cibles — il n'y a pas
d'interrupteur d'édition séparé, ni de redémarrage pour passer la page en
lecture seule. À la place, dans **Réglages → Comptes**, créez des
**comptes en lecture seule** pour ceux qui ne font que regarder, et des
comptes administrateur pour ceux qui modifient. Ces comptes sont stockés
dans `data/users.json` (empreintes de mots de passe seulement). Sans
aucune connexion configurée, le premier compte administrateur se crée
depuis la machine même où tourne curveping (`https://localhost:8518`,
**Réglages → Comptes**) — jamais depuis le réseau. Mot de passe `passwd=`
oublié ? Il n'est pas stocké — relancez avec un nouveau. Le mot de passe
d'un compte Web est réinitialisé par un autre administrateur dans
**Réglages → Comptes** — ou hors ligne, curveping arrêté :
`./cping reset-password UTILISATEUR` depuis le répertoire d'installation.

Ou avec Docker (amd64 / arm64 / armv7) — les mêmes étapes s'appliquent ;
les mots après le nom de l'image sont ceux de curveping, ajoutez donc une
connexion à la fin quand vous arrivez à cette étape :

```bash
docker build -t curveping https://github.com/route66traffic66-star/curveping.git#main
docker run -d --name curveping --restart unless-stopped -p 8518:8518 -v curveping_data:/data curveping
```

> La première commande construit l’image à partir du code actuel. L’image de Docker Hub n’est plus mise à jour (elle reste à curveping 1.5.1) ; ne l’utilisez pas.

**Extensions et confiance, sans détour :** par défaut, curveping exécute le code de `probes/` à côté du binaire (sinon dans le dossier de travail) — les cinq extensions officielles du paquet et tout ce que vous y mettez, avec les mêmes règles. Une extension tourne avec les privilèges de curveping. curveping refuse un dossier ou un fichier de `probes/` que le groupe ou d'autres peuvent écrire, ou qui appartient à un autre compte. Démarrez avec `--no-probes` pour les seuls types intégrés. Les extensions DNS, SMTP et SSH sont des scripts et demandent Python 3.6+ (3.15 recommandé), Ruby 2.5+ (4.0 recommandé) et Bash 5.0+ (5.3 recommandé, avec GNU coreutils) sur la machine ; sans l'un d'eux, ou trop ancien, Réglages → Extensions la marque « runtime manquant » / « runtime trop ancien » avec les versions, et son type n'est pas proposé. Dans l'image Docker, seules les extensions compilées LDAP et traceroute fonctionnent, pour la même raison.

## Surveillance multipoint

Un curveping mesure depuis un seul endroit. Pour surveiller les mêmes
services **depuis plusieurs lieux**, lancez un curveping par lieu et laissez
**Zabbix** les rassembler — aucun appairage maître/esclave à configurer :
Zabbix interroge le point de terminaison de statistiques en lecture seule
de chaque curveping une fois par minute et s'occupe de l'agrégation, des
tableaux de bord et des alertes. **[Un exemple complet et détaillé —
trois sites, chaque étape](docs/ZABBIX.md)**. curveping a aussi sa propre
grappe leader/suiveurs ([comment la monter](docs/CLUSTER.md)) : les
suiveurs copient les cibles du leader et lui rapportent leurs résultats,
et les comptes sont gérés sur le leader et synchronisés vers les
suiveurs, où ils sont en lecture seule.

## Mise en production

Tout ce qui suit est une ligne prête à l'emploi — copiez-la telle quelle
(avec votre propre mot de passe à la place de `change-me`) :

| Je veux… | Lancer |
|---|---|
| Essayer, sans connexion | `./cping` |
| Exiger une connexion | `./cping user=admin passwd=change-me` |
| Plusieurs utilisateurs | `./cping user=alice,bob passwd=alice-pw,bob-pw` |
| Modifier les cibles et les comptes | connectez-vous comme administrateur dans l'interface Web |
| Garder 30 jours d'historique (défaut et maximum 93) | `./cping --days=30 user=admin passwd=change-me` |
| Utiliser mon propre certificat HTTPS | `./cping --tls-cert=fullchain.pem --tls-key=key.pem user=admin passwd=change-me`, ou **Réglages → HTTPS** |
| HTTP au lieu de HTTPS | `./cping --http` |
| Écouter sur 127.0.0.1 seulement, en HTTP (derrière un proxy) | `./cping --localhost` |
| Lancer en arrière-plan | `nohup ./cping user=admin passwd=change-me >> curveping.log 2>&1 &` |
| Vérifier une installation avant de (re)démarrer : options, connexion, données, port, extensions | `./cping --check user=admin passwd=change-me` |
| Créer un jeton Zabbix (mode fichier 600, jamais affiché) | `./cping --gen-token=zabbix.token` |
| Afficher toutes les commandes | `./cping --help` |

Les arguments peuvent venir dans n'importe quel ordre ; le port est
toujours 8518. Chaque démarrage journalise un bref résumé de sécurité (où
il écoute, connexion, modification, Zabbix, extensions) ; tout ce qui est
exposé est marqué `!`.

**HTTPS :** une nouvelle installation sert la page en HTTPS avec un
certificat auto-signé qui se renouvelle tout seul. Une installation mise à
jour depuis 1.0.0 reste en `http://` jusqu'à ce que vous activiez HTTPS dans
**Réglages → HTTPS** — voir [le guide](docs/GUIDE.md#https).

**Comparaison :** le menu **COMPARE** sous le graphique superpose la
période précédente, hier ou la semaine dernière sous forme de ligne de
médiane en pointillés.

**Exporter / importer des cibles :** ✎ targets → ⇩ export / ⇧ import…
déplace une liste de cibles sous forme de fichier JSON, partagé avec
pingping — voir [le guide](docs/GUIDE.md#export-and-import) et la
[spécification du format](docs/targets-format.md).

> **PING affiche 100 % de perte ?** Autorisez l'ICMP sans privilèges une
> fois :
> `echo 'net.ipv4.ping_group_range = 0 2147483647' | sudo tee /etc/sysctl.d/99-curveping.conf && sudo sysctl --system`
> (Les cibles TCP n'ont besoin de rien.) D'autres options sont dans le
> [guide](docs/GUIDE.md#allow-icmp-ping-without-root).

## Plus

Tout le reste se trouve dans le **[guide complet](docs/GUIDE.md)** :
[surveillance multipoint avec Zabbix](docs/ZABBIX.md) ·
[détails Docker](docs/GUIDE.md#docker) ·
[service systemd](docs/GUIDE.md#run-as-a-systemd-service) ·
[proxy inverse](docs/GUIDE.md#behind-a-reverse-proxy) ·
[gestion des cibles](docs/GUIDE.md#managing-targets) ·
[données et sauvegarde](docs/GUIDE.md#data-retention-and-backup) ·
[lire le graphique](docs/GUIDE.md#reading-the-chart) ·
[mise à niveau](docs/GUIDE.md#upgrading) ·
[dépannage](docs/GUIDE.md#troubleshooting) ·
[API HTTP](docs/API.md) ([OpenAPI 3.1](docs/openapi.yaml)) ·
[compiler depuis les sources](docs/GUIDE.md#build-from-source)

🌐 [English / 中文 / Español / Français / Português / Deutsch / Русский / 日本語 / 한국어 / Bahasa Indonesia / Tiếng Việt / العربية / हिन्दी / বাংলা / اردو / Türkçe / ไทย](docs/LANGUAGES.md)

---

Lien ami : [SmokePing](https://github.com/oetiker/SmokePing) ·
Projet frère : [pingping](https://github.com/route66traffic66-star/pingping) (le même oscilloscope sans cgo) ·
[⭐ Star](https://github.com/route66traffic66-star/curveping) ·
[GitHub Sponsors](https://github.com/sponsors/route66traffic66-star)

Licence : Apache 2.0

## Faire tourner curveping comme service pour d'autres personnes

`--public-only` (ou `CURVEPING_PUBLIC_ONLY=1`) fait que curveping ne mesure
que les adresses Internet publiques. La boucle locale, les adresses
privées, de liaison locale, le NAT de niveau opérateur, les plages de
documentation et l'adresse de métadonnées cloud (169.254.169.254) sont
refusés, vérifiés sur l'adresse réellement connectée, de sorte qu'un nom
qui se résout en adresse privée, le DNS rebinding et les redirections
HTTP sont aussi interceptés. Dans ce mode les extensions sont désactivées ; un `--probes` explicite est refusé.
