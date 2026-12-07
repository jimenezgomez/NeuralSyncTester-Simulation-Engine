# Requisitos

Lista de trabajo para mantener este motor en paridad de resultados con `cuda-mtpm` (submódulo hermano: `../cuda-mtpm` en NeuralSyncTester)
(spec legible: `mtpm/reference.py`; kernels: `mtpm/csrc/`). Cada requisito indica su estado.
Las definiciones de ataques y reglas se cambian solo con aprobación del dueño del proyecto.

**Dirección del proyecto.** R12 se hará en otra rama que se unirá a esta. El software pasará de simulación por lotes a visualización y análisis de sesiones
en una interfaz web: reproducir en detalle una sesión de cuda-mtpm, replicarla y compararla con otra red u
otro RNG (p. ej. entropía del SO). Ese alcance completo va en otra rama; aquí se preparan las bases
(reproducibilidad, paridad verificada, componentes intercambiables).

**Principio: modularidad.** Cada pieza que puede variar (regla de aprendizaje, cableado multicapa, ataque,
RNG, desempate) es un componente elegido por nombre. Añadir uno nuevo no debe exigir cambiar el código que
ya existe, salvo registrarlo. Ver R11.

## Hecho (rama `parity/cuda-mtpm`)

- Pesos iniciales uniformes en {-L..L}.
- MAJORITY: el voto reemplaza solo la última capa; las capas ocultas aprenden con sus propias σ.
- MAJORITY: primer voto en el paso 0-based 101 (`step & 1 && step >= 100`); empate entre patrones → patrón
  de mayor valor (codificación LSB primero, bit j = σ_j > 0).
- `iteration_limit` simula exactamente ese número de pasos.
- Éxito de atacante: `score >= 0.98` (score = fracción de pesos iguales a A), evaluado sobre todos los
  atacantes; columna `attack_sessions.successful_attackers`. El resultado en memoria incluye el score de cada
  atacante (`AttackResult.AttackerScores`, en orden de máquina).

## R1. Desempate configurable del flip geométrico — hecho en Go; falta en cuda-mtpm

- [x] Componente `attacks.TieBreaker`, elegido con `tie_break` en `simulation.yaml`: `LOWEST_INDEX`
  (por defecto, como cuda-mtpm) o `RANDOM` (uniforme entre empatados, sacado del RNG de la sesión, así que
  es reproducible con semilla). Nuevas estrategias: `RegisterTieBreaker`.
- [x] Aplica a GEOMETRIC y a la corrección previa al voto de MAJORITY.
- [x] Se guarda por sesión (`attack_sessions.tie_break`).
- [ ] cuda-mtpm: añadir la misma opción (kernel y `reference.py`) con el mismo nombre. Para que `RANDOM`
  coincida bit a bit, cuda-mtpm debe usar el mismo flujo auxiliar que Go: Philox con stream 2 y contador de
  sorteos por sesión (`pkg/tpm/tpm_rng/philox.go`, `streamAux`), y multiplicar-desplazar para el índice. Hoy
  el orden de los sorteos en Go es: por paso, atacantes en orden de máquina, solo cuando hay empate.

## R2. Verificación cruzada de paridad — hecho (bit a bit); falta la parte estadística

- [x] `internal/engine/cudaparity`: con PHILOX y SPLITMIX, cada sesión reproduce exactamente a cuda-mtpm:
  paso de sync, pasos de aprendizaje y pesos iguales a A de cada atacante, en 7 redes (capa única, tree,
  partial, full, hasta 3 capas), las 3 reglas y los 3 ataques (42 casos, incluye sesiones que no sincronizan).
- [x] Datos de referencia regenerables: `tools/cuda_parity/gen_golden.py` (registra el commit de cuda-mtpm).
  Regenerar y volver a pasar los tests cada vez que cambie cuda-mtpm.
- [ ] Estadística con OS_ENTROPY (no se puede comparar bit a bit): distribución del tiempo de sync y éxito de
  ataques frente a cuda-mtpm en la capa única (Ruttor, L = 1..6) y la rejilla de `docs/mtpm_two_layer.md`.
  Criterio de aceptación por definir (p. ej. dentro de 3σ).

## R3. Reproducibilidad con semilla — hecho

- [x] Paquete `pkg/tpm/tpm_rng` con generadores elegidos por nombre (`rng.generator`, `rng.seed` en
  `simulation.yaml`): `PHILOX` (por defecto, como cuda-mtpm), `SPLITMIX`, ambos bit a bit iguales a
  cuda-mtpm, y `OS_ENTROPY` (crypto/rand, no reproducible). Nuevos generadores: implementar `Generator` y llamar a `tpm_rng.Register`.
- [x] La repetición r de una configuración es la sesión r: todos los tipos de ataque ven las mismas sesiones
  A/B (comparación pareada), como en cuda-mtpm.
- [x] Se guarda por sesión `rng`, `rng_seed` (NULL si no hay semilla) y `session_index` en ambas tablas.
  Una sesión con semilla se reproduce con la misma configuración, generador, semilla e índice.
- [ ] Repetir una sola sesión sin correr el lote completo (necesario para la interfaz web; ver R12).

## R4. Espera de MAJORITY configurable — pendiente

- cuda-mtpm admite espera fija (100, Ruttor; por defecto) o T_sync/3 (Shacham). Go solo tiene 100 fijo
  (`START_PHASE_THRESHOLD`).
- T_sync/3 exige conocer T_sync antes de atacar. Con un RNG de contador ya es posible en Go: sincronizar
  primero y luego repetir la sesión con los atacantes, regenerando los inputs desde (semilla, sesión, paso).
  Con OS_ENTROPY habría que guardar la transcripción.

## R5. Reglas de aprendizaje alternativas para capas ocultas — en exploración

- `prop`, `gate`, `chain`, `wchain`, `bp/full`, `bp/gated`: solo en `cuda-mtpm/scripts/explore_learning_rules.py`.
- Si alguna pasa al núcleo de cuda-mtpm, añadirla aquí como regla seleccionable (no reemplazar las clásicas),
  con la misma reducción exacta a la regla clásica para H = 1, y extender `gen_golden.py` con ella.
- Las reglas `bp`/`prop` necesitan los pesos y σ de las capas siguientes: se implementan con
  `NetworkLearnRule` y se registran con `RegisterNetwork` (R11), usando `Network.InputIndex` para recorrer
  los enlaces hacia abajo.

## R6. Entradas con M > 1 — parcialmente hecho

- [x] Los generadores PHILOX y SPLITMIX rechazan M ≠ 1 al cargar los lotes (como cuda-mtpm, solo ±1).
  OS_ENTROPY sigue admitiendo M > 1.
- [ ] Decidir si M > 1 se mantiene (y se implementa en cuda-mtpm) o se elimina.

## R7. Límites de arquitectura — pendiente

- Voto de MAJORITY: cuda-mtpm admite K_last <= 12, Go <= 64. cuda-mtpm: H <= 8, L <= 127.
- Validar en la carga de lotes que una configuración corra en ambos motores, o documentar las que no.

## R8. Métricas en el análisis — pendiente

- Tasa de éxito como en la literatura: por atacante para SIMPLE/GEOMETRIC
  (`successful_attackers / attacker_count`), "algún atacante" para MAJORITY.
- Excluir sesiones `LIMIT_REACHED` de las métricas de ataque (cuda-mtpm les asigna overlap -1).
- `attacker_overlaps` y `best_attacker_overlap` son similitud coseno; el equivalente del "overlap" de
  cuda-mtpm es `best_attacker_score`.
- Decidir si se guarda en la BD el score de cada atacante (`AttackerScores`).

## R9. Tests — parcialmente hecho

- [x] Paridad de sesiones completas (R2), vectores de RNG, desempate, voto y umbral de éxito.
- [ ] Capa de BD (inserciones y migraciones de columnas) y comandos.

## R10. Mantenimiento

- Las filas guardadas antes de `parity/cuda-mtpm` usan la semántica anterior: no mezclarlas con las nuevas
  (usar otro `database_name`).
- `config/simulation.yaml`: `batch_path` apunta a `config/experimento_slim/attacks`, que no existe.
- `internal/dbmanager/schemas/` es una copia divergente de `db/schemas/` (la que se aplica); unificar o borrar.

## R11. Registro uniforme de componentes — hecho

- [x] Registro genérico `pkg/registry`, usado por todos los componentes intercambiables:
  reglas de aprendizaje (`tpm_learnRules.Register` / `RegisterNetwork`), escenarios de cableado
  (`tpm_stimHandlers.Register`), tipos de ataque (`attacks.RegisterAttack`), RNG (`tpm_rng.Register`) y
  desempate (`attacks.RegisterTieBreaker`). Añadir uno es crear un archivo con su implementación y
  registrarlo en su `init`; no se toca código existente.
- [x] Los nombres que aceptaban los `switch` siguen funcionando (tests de compatibilidad). Se guarda siempre
  el nombre canónico: `HEBBIAN`, `ANTI-HEBBIAN`, `RANDOM-WALK`; `NO_OVERLAP`, `PARTIAL_OVERLAP`,
  `FULL_OVERLAP`; `SIMPLE`, `GEOMETRIC`, `MAJORITY`. Los lotes actuales ya usaban esos nombres.
- [x] `attack_modes`, `rng.generator` y `tie_break` desconocidos fallan al arrancar, listando los disponibles.
- [x] Reglas que ven toda la red: interfaz `tpm_learnRules.NetworkLearnRule`, que recibe `Network` (pesos,
  entradas y σ de todas las capas, más `InputIndex`, el cableado como mapa de índices). Las reglas por capa
  existentes no cambian: `PerLayer` las adapta. Los escenarios exponen `InputIndex` mediante la interfaz
  opcional `tpm_stimHandlers.InputIndexer` (comprobado contra el cableado real).
- [x] Compatibilidad entre motores: cada componente declara en su registro `Meta.Engines`
  (`registry.CudaMtpm` si coincide bit a bit con cuda-mtpm) y una descripción. Al arrancar se avisa si un
  lote usa algo sin equivalente (p. ej. `tie_break: RANDOM`). Un test exige que todo lo declarado compatible
  esté cubierto por los datos de referencia de `gen_golden.py`.
- [ ] Código muerto: el cargador de lotes antiguo (`LoadBatchSettingsFromFile`, `batchConfigTypes.go`) tiene
  un `switch` por escenario y solo se usa desde código comentado. Se revisará con el trabajo de la web (R12).

## R12. Bases para la interfaz web — pendiente (alcance de otra rama)

- Repetir una sesión concreta paso a paso desde (configuración, generador, semilla, índice de sesión), sin BD.
- Exponer el estado por paso (pesos, σ por capa, τ, quién aprende) para visualizarlo; hoy existe un sistema
  de snapshots por SSE (`TrackedMTPMSession`) que puede servir de punto de partida.
- Comparar dos sesiones: misma red con otro RNG o semilla, u otra red con la misma secuencia de inputs.
