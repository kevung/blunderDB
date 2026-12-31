#!/bin/bash
# Mesures de l'étude PureTD (#1151), une à la fois, mémoire bornée.
# usage: mesures.sh vitesse|justesse|noyau   (depuis build-etude/)
set -u
# Préparation de la variante sans FMA (une fois, depuis ~/src/puretd-amont) :
#   sed -e 's/_mm512_fmadd_ps((a), (b), (c))/_mm512_add_ps(_mm512_mul_ps((a), (b)), (c))/' \
#       -e 's/_mm256_fmadd_ps((a), (b), (c))/_mm256_add_ps(_mm256_mul_ps((a), (b)), (c))/' \
#       c_api/backend_simd.c > c_api/backend_simdnofma.c
#   backend_simdnofma.build.sh = celui de simd, BACKEND_CFLAGS="-std=gnu11 -ffp-contract=off"
#   (cd c_api && OUT=../build-etude CFLAGS_EXTRA=-ffp-contract=off bash build.sh simdnofma)
#   gcc ... ptd_banc.c -lpuretd_simd(nofma) -o build-etude/ptd_banc_simd(nofma)
run() { echo "$(date +%T) charge $(cut -d" " -f1-3 /proc/loadavg) : $*" >> charge.log; systemd-run --user --scope -q -p MemoryMax=5G "$@"; }
case "$1" in
vitesse)
  # 300 items : 150 coups et 50 videaux de match, 100 jumeaux money ; un cœur.
  python3 -c "
import json
L=open('items.jsonl').read().splitlines(); P=open('ptd.txt').read().splitlines()
k=[json.loads(l)['kind'] for l in L]; m=[json.loads(l)['money'] for l in L]
idx=[i for i in range(len(L)) if k[i]=='checker' and not m[i]][:150]+[i for i in range(len(L)) if k[i]=='cube' and not m[i]][:50]+[i for i in range(len(L)) if k[i]=='checker' and m[i]][:70]+[i for i in range(len(L)) if k[i]=='cube' and m[i]][:30]
open('v_items.jsonl','w').write('\n'.join(L[i] for i in idx)+'\n'); open('v_ptd.txt','w').write('\n'.join(P[i] for i in idx)+'\n')"
  export GOMAXPROCS=1
  for lv in Instant Quick Smart; do run ./banc grebe v_items.jsonl $lv 1 0 v_grebe-$lv.jsonl; done
  run ./banc-p5L grebe v_items.jsonl Quick 1 0 v_grebe5L-Quick.jsonl
  unset GOMAXPROCS
  for net in cf5L cf4L p5L p4L; do for pl in 0 1; do
    run ./ptd_banc $net.bin $pl 0.08 1 $net-$pl < v_ptd.txt > v_$net-$pl.jsonl; done; done
  run ./ptd_banc cf5L.bin 1 0 1 cf5L-1full < v_ptd.txt > v_cf5L-1full.jsonl
  # multicœur : débit à 8 fils, et latence d'une décision Grebe à 8 cœurs
  run ./ptd_banc cf5L.bin 1 0.08 8 cf5L-1-t8 < v_ptd.txt > v_cf5L-1-t8.jsonl
  run ./banc grebe v_items.jsonl Quick 8 0 v_grebe-Quick-w8.jsonl
  run ./banc grebe v_items.jsonl Quick 1 8 v_grebe-Quick-f8.jsonl
  ;;
justesse)
  for lv in Quick Smart; do run ./banc grebe items.jsonl $lv 8 0 j_grebe-$lv.jsonl; done
  run ./banc-p5L grebe items.jsonl Quick 8 0 j_grebe5L-Quick.jsonl
  run ./banc-p5L grebe items.jsonl Smart 8 0 j_grebe5L-Smart.jsonl
  run ./banc-p4Lnew grebe items.jsonl Quick 8 0 j_grebe4Lnew-Quick.jsonl
  for net in cf5L cf4L; do for pl in 0 1; do
    run ./ptd_banc $net.bin $pl 0.08 8 $net-$pl < ptd.txt > j_$net-$pl.jsonl; done; done
  run ./ptd_banc p5L.bin 0 0 8 p5L-0 < ptd.txt > j_p5L-0.jsonl
  run ./ptd_banc p5L.bin 1 0.08 8 p5L-1 < ptd.txt > j_p5L-1.jsonl
  ;;
noyau)
  # Gain isolé de chaque optimisation interdite ou délicate chez nous, sur
  # v_ptd.txt (mêmes 300 positions réelles), 5L cubeful et prob5, 0 et 1-ply :
  #   fma+delta = amont tel quel ; nofma : _mm256_add_ps(_mm256_mul_ps) et
  #   -ffp-contract=off ; delta=0 : BGC_SIMD_DELTA0=0 (couche 0 complète).
  for net in cf5L p5L; do for pl in 0 1; do for th in 1 8; do
    for v in simd simdnofma; do for d in 1 0; do
      BGC_SIMD_DELTA0=$d run ./ptd_banc_$v $net.bin $pl 0.08 $th $net-$pl-$v-d$d-t$th \
        < v_ptd.txt > k_$net-$pl-$v-d$d-t$th.jsonl
    done; done
    for f in k_$net-$pl-*-t$th.jsonl; do python3 -I compare.py k_$net-$pl-simd-d1-t$th.jsonl $f; done
  done; done; done 2>&1 | tee k_temps.txt
  [ "${NOYAU_TEMPS_SEUL:-0}" = 1 ] && exit 0
  # Écarts numériques (tous les candidats) et dépendance au nombre de fils.
  for net in cf5L p5L; do for pl in 0 1; do
    for v in simd simdnofma; do for d in 1 0; do for th in 1 8; do
      PTD_ALLSCORES=1 BGC_SIMD_DELTA0=$d run ./ptd_banc_$v $net.bin $pl 0.08 $th x \
        < v_ptd.txt > n_$net-$pl-$v-d$d-t$th.jsonl
    done; done; done
    for f in n_$net-$pl-*.jsonl; do python3 -I compare.py n_$net-$pl-simdnofma-d0-t1.jsonl $f; done
    for v in simd simdnofma; do for d in 1 0; do
      python3 -I compare.py n_$net-$pl-$v-d$d-t1.jsonl n_$net-$pl-$v-d$d-t8.jsonl; done; done
  done; done 2>&1 | tee k_ecarts.txt
  ;;
esac
