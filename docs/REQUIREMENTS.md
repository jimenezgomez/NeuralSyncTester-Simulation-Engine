# Requisitos pendientes

Lista de trabajo para mantener este motor en paridad de resultados con `~/Documents/TPM/cuda-mtpm`
(spec legible: `mtpm/reference.py`; kernels: `mtpm/csrc/`). Cada requisito indica su estado.
Las definiciones de ataques y reglas se cambian solo con aprobación del dueño del proyecto.

## Ya alineado (rama `parity/cuda-mtpm`)

- Pesos iniciales uniformes en {-L..L}.
- MAJORITY: el voto reemplaza solo la última capa; las capas ocultas aprenden con sus propias σ.
- MAJORITY: primer voto en el paso 0-based 101 (`step & 1 && step >= 100`); empate entre patrones → patrón
  de mayor valor (codificación LSB primero, bit j = σ_j > 0).
- GEOMETRIC/MAJORITY: empate en el menor |h| → neurona de menor índice.
- `iteration_limit` simula exactamente ese número de pasos.
- Éxito de atacante: `score >= 0.98` (score = fracción de pesos iguales a A), evaluado sobre todos los
  atacantes; nueva columna `attack_sessions.successful_attackers`.

## R1. Desempate configurable del flip geométrico — pendiente

- Por defecto: menor índice (igual que cuda-mtpm). Alternativa: uniforme al azar entre las neuronas empatadas.
- Aplica a GEOMETRIC y a la corrección previa al voto de MAJORITY (`flipLowestLocalField`).
- Se elige por configuración (p. ej. `simulation.yaml` o el batch), no recompilando.
- El modo usado se guarda por sesión en la BD, para no mezclar resultados de modos distintos.
- Paridad: cuda-mtpm necesita la misma opción (RNG contador en kernel y en `reference.py`); acordar el nombre
  del parámetro en ambos repos.
- Relevante sobre todo con última capa estrecha (N pequeño en tree/partial), donde los empates son frecuentes.

## R2. Verificación cruzada de paridad — pendiente

- Comparar estadísticamente Go vs cuda-mtpm en un conjunto fijo de configuraciones: capa única (valores de
  Ruttor, L = 1..6) y la rejilla de dos capas de `cuda-mtpm/docs/mtpm_two_layer.md` (tree, partial, full).
- Métricas: distribución del tiempo de sync, pasos de aprendizaje, tasa de sync dentro del límite, y por ataque
  el éxito por atacante y por sesión.
- Criterio de aceptación por definir (p. ej. diferencias dentro de 3σ).

## R3. Reproducibilidad con semilla — pendiente (propuesta)

- Go usa `crypto/rand` sin semilla; cuda-mtpm usa Philox4x32-10 con contador (seed, sesión, paso/máquina).
- Portar el mismo generador a Go permitiría comparar bit a bit contra `reference.py` en vez de solo
  estadísticamente, y reproducir sesiones concretas.

## R4. Espera de MAJORITY configurable — pendiente

- cuda-mtpm admite espera fija (100, Ruttor; por defecto) o T_sync/3 (Shacham). Go solo tiene 100 fijo
  (`START_PHASE_THRESHOLD`).
- T_sync/3 exige conocer T_sync antes de atacar: en Go hace falta un modelo de dos pasadas (sync y luego
  reproducir la transcripción), como en cuda-mtpm.

## R5. Ataques multicapa (GEOMETRIC_ML, MAJORITY_ML) — en espera de aprobación

- Propuestos en `cuda-mtpm/docs/handoffs/step2_multilayer_attacks.md` (no implementados allí todavía).
- Se añaden como tipos nuevos; los actuales (solo última capa) no cambian.
- Implementar en ambos repos con las mismas decisiones (A1–A3, B1–B3 del handoff).

## R6. Reglas de aprendizaje alternativas para capas ocultas — en exploración

- `prop`, `gate`, `chain`, `wchain`, `bp/full`, `bp/gated`: solo en `cuda-mtpm/scripts/explore_learning_rules.py`.
- Si alguna pasa al núcleo de cuda-mtpm, añadirla aquí como regla seleccionable (no reemplazar las clásicas),
  con la misma reducción exacta a la regla clásica para H = 1.

## R7. Entradas con M > 1 — decisión pendiente

- Go admite entradas en ±{1..M}; cuda-mtpm solo ±1. Los batches actuales usan M = 1.
- Opciones: restringir Go a M = 1 (validar al cargar) o implementar M > 1 en cuda-mtpm.

## R8. Límites de arquitectura — pendiente

- Voto de MAJORITY: cuda-mtpm admite K_last <= 12, Go <= 64. cuda-mtpm: H <= 8, L <= 127.
- Validar en la carga de batches que una configuración corra en ambos motores, o documentar las que no.

## R9. Métricas en el análisis — pendiente

- Tasa de éxito como en la literatura: por atacante para SIMPLE/GEOMETRIC
  (`successful_attackers / attacker_count`), "algún atacante" para MAJORITY.
- Excluir sesiones `LIMIT_REACHED` de las métricas de ataque (cuda-mtpm les asigna overlap -1).
- `attacker_overlaps` y `best_attacker_overlap` son similitud coseno; el equivalente del "overlap" de
  cuda-mtpm es `best_attacker_score`.

## R10. Tests — pendiente

- Hay tests de las piezas alineadas (`internal/engine/attacks/parity_test.go`), pero no de los bucles de
  sync/ataque ni de la capa de BD.
- Añadir tests de un paso completo de cada ataque con estados construidos a mano.

## R11. Mantenimiento

- Las filas guardadas antes de `parity/cuda-mtpm` usan la semántica anterior: no mezclarlas con las nuevas
  (usar otro `database_name`).
- `config/simulation.yaml`: `batch_path` apunta a `config/experimento_slim/attacks`, que no existe.
- `internal/dbmanager/schemas/` es una copia divergente de `db/schemas/` (la que se aplica); unificar o borrar.
