# Iluminación sin parpadeo y animaciones guardadas en el GMMK 3 PRO HE

**75 % Wireless ANSI · 3794:B315 · KBv104 · RFv202 · LEDv104**<br>
Investigación del 26 de diciembre de 2026 · Community 0.1.7 · Glorious CORE instalado 2.1.24

**El firmware ya separa la recepción de los colores y su guardado. La interrupción ocurre cuando los guarda.** Para los 20 LED laterales, todas las rutas individuales verificadas llegan a una tarea que pausa el temporizador de barrido. Pasar el envío a otro hilo del PC mantendría fluida la aplicación, pero dejaría intacta esa pausa dentro del teclado.

| Lo que queremos hacer | Resultado |
| --- | --- |
| Mostrar los dos laterales con el mismo color, llenarlos desde arriba y vaciarlos en el mismo orden | La rutina de barrido emulada produjo los 80 estados previstos para cuatro colores. El PC proporcionó cada estado. |
| Refrescar los 20 RGB por USB sin guardar | No encontré una vía que lo haga. Un cambio individual evita una de las dos tareas de almacenamiento. La del controlador de luz sigue activa. |
| Aplicar el cambio y guardar en paralelo sin parpadeo | El guardado ya está diferido. Mientras se realiza, el controlador detiene el barrido y sus rutinas de almacenamiento enmascaran interrupciones. |
| Reproducir una animación propia después de cerrar la app | Hay efectos incorporados y una tabla de colores y modos. No encontré un cargador ni un reproductor de secuencias personalizadas. |
| Reducir los destellos al editar | Se pueden agrupar cambios y omitir envíos idénticos. Cada aplicación restante aún podría producir un destello. |

**Alcance.** En el teclado físico solo consulté las interfaces, el perfil y las versiones. Las pruebas de iluminación de esta investigación se hicieron en memoria. No envié efectos, no cambié perfiles, no ejecuté el actualizador y no modifiqué la aplicación ni el firmware. La duración del parpadeo físico sigue sin medirse.

## 1. Cómo identifiqué la revisión

La [consulta por cable](lightinginfo/main.go) devolvió las tres versiones en esta sesión. Encontré dos paquetes diferentes con el mismo nombre `1610.zip`. El utilizado en el [primer análisis](ANIMACIONES_USB.md) corresponde a una revisión anterior.

| Comprobación | Teclado conectado | Primer paquete y catálogo | Segundo paquete |
| --- | --- | --- | --- |
| USB | `3794:B315` | `342D:E3D8` | `3794:B315`, también incluye `3794:B304` |
| Revisión de teclado | `0104` y `KBv104` | `0103` | `0104` en el descriptor USB |
| RF | `RFv202` | `200` según catálogo | `202` en la respuesta emulada |
| LED | `LEDv104` | `103` según catálogo | `104` en la respuesta emulada |
| Posiciones laterales | Diez por lado en el [barrido físico anterior](SIDE_LIGHTS.md) | El mensaje individual terminaba en la posición 125 | La rutina lateral recorre exactamente de 128 a 147 |

**Procedencia.** CORE asocia `GMMK3PROHE75WirelessANSI` con el ID 1610 para el teclado y 1733 para el receptor. En el archivo instalado `resources/app.asar`, las líneas 8017–8060, 39670–39678, 41232 y 41301–41321 de `out/main/index.js` permiten seguir la identificación y la construcción de la URL. La primera ruta llevó al [paquete anterior](https://nyc3.digitaloceanspaces.com/gloriouscore/Glorious_Core/GMMK3_HE/1610.zip).

El [catálogo de producción](https://gloriouscore.nyc3.digitaloceanspaces.com/CORE2/versions-manifest.prod.json) apunta al [actualizador de Glorious](https://gloriouscore.nyc3.digitaloceanspaces.com/Glorious_Core/GMMK3_HE/Glorious_upgrade_tool.zip). Dentro del ejecutable encontré otra dirección base, en el desplazamiento decimal 6028832. Al combinarla con el ID del teclado se obtuvo el [paquete de referencia que coincide con B315](https://muninn.nyc3.digitaloceanspaces.com/Staging/Glorious_Core/GMMK3_HE/1610.zip). Aunque CORE prepara un campo `web_path`, la definición `UpgradeInfo` del `driver.proto` descargado no lo incluye. La inspección estática no establece qué ruta elegiría el actualizador al ejecutarse.

**Confianza alta en el modelo y las versiones.** La segunda copia procede de una ruta llamada `Staging`. No hay una lectura completa de la memoria del teclado para certificar identidad byte por byte, ni se verificó su idoneidad para instalarla. Se conserva únicamente como referencia de análisis. Las huellas identifican los archivos estudiados.

## 2. Qué hace el «commit» y por qué puede verse en todas las teclas

1. **Community** espera a que se estabilice la selección y guarda el estado local. Para una edición individual transmite nueve páginas RGB y tres de modos. El [codificador](../protocol/perkey.go) maneja 168 posiciones lógicas. El guardado local en SQLite y el guardado dentro del teclado son operaciones independientes.
2. **El controlador RF** procesa esas páginas incluso en la ruta por cable. Al llegar la última página RGB o la última de modos, marca una actualización pendiente. Son los índices **8 y 2** contando desde cero. La revisión antigua usaba el 6 para RGB. No hay una orden final separada que la app pueda quitar de este envío.
3. **La tarea RF** prepara un registro de 1024 bytes y solicita almacenarlo. Envía al controlador LED un mensaje interno de tipo 6 de 709 bytes. Su contenido útil son 512 bytes para colores y 192 para modos, incluidos espacios adicionales respecto de la tabla del PC.
4. **El controlador LED** copia ambas tablas en RAM. Cada recepción válida por esa ruta deja activo el indicador de guardado. El bucle principal lo atiende en una llamada posterior. La nueva imagen ya puede utilizarse en RAM.
5. **Al guardar**, el controlador desactiva el temporizador 1, escribe `0x3F` en el puerto del barrido, prepara y solicita almacenar un registro de 1024 bytes y vuelve a activar el temporizador. Las dos rutinas de almacenamiento también deshabilitan las interrupciones durante parte de su ejecución.

La conexión con el refresco se comprobó siguiendo el vector de interrupción hasta el código que calcula los colores laterales. El barrido normal usa ese mismo temporizador y ese mismo puerto. Durante el guardado, la pausa se extiende para incluir las operaciones de memoria. **Esto explica cómo una edición lateral puede interrumpir luces que no se editaron.** La emulación no mide si se percibe como oscuridad, un destello o una breve congelación. Tampoco descarta que al cambiar de efecto se reinicie su fase.

## 3. Qué pasó al intentar evitar el guardado

Los siguientes resultados proceden de [pruebas reproducibles sin USB](verify_b315.py). Los momentos en que se atienden las tareas se eligieron deliberadamente para comparar casos. No equivalen a una medición del calendario real del dispositivo.

| Prueba | Resultado observado en el emulador |
| --- | --- |
| Procesar juntas las 12 páginas o atender cada grupo por separado | Una pausa al agruparlas. Dos al separarlas, con colores nuevos y modos anteriores en el estado intermedio. Repetir datos idénticos volvió a activar el guardado. |
| Dejar llegar dos imágenes antes de ejecutar la tarea de guardado LED | Las dos se pudieron representar en RAM. Hubo una pausa al guardar y se recuperó solo la última imagen. El PC no controla ese aplazamiento en las rutas verificadas. |
| Cambiar un solo RGB con el modo fijo ya activo | En las 20 posiciones se evitó el guardado de la tabla RF. Las 20 actualizaciones volvieron a enviar la tabla completa al controlador LED y a pausar el barrido. |
| Cambiar el par izquierdo y derecho con órdenes individuales | Si ambas llegan antes de procesar la cola, comparten un envío y una pausa. Al procesarlas por separado aparece primero el cambio izquierdo y hay dos pausas. Falta una garantía de actualización simultánea. |
| Enviar solo parte del RGB | La página 7 sola no activó la actualización. Las páginas 6 a 8 movieron el punto, pero cambiaron 35 bytes ajenos a los laterales en la tabla de prueba, incluido el RGB de Esc. Son bytes, no 35 teclas. |
| Enviar las nueve páginas RGB manteniendo los modos anteriores | Conservó los colores de control y la insignia en ese caso. Aún se solicitó el guardado en ambos controladores. Sería una optimización para investigar en ediciones de color, sin garantía de eliminar el destello. |
| Cambiar el efecto de zona | En los dos ensayos se solicitó guardar la configuración RF en 14 bloques de 32 bytes. El mensaje interno de configuración no activó el indicador de guardado de la tabla LED. Un cambio de zona tiene un recorrido distinto. |

No atribuiría los cambios que vimos antes en Espacio y Retroceso a esta prueba de páginas parciales. Establece un riesgo de mezclar datos al acortar envíos. No disponemos de una captura del instante en que esas teclas cambiaron.

### Hay mensajes temporales, con otras funciones

- Un mensaje interno de tipo 8 cambió una tripleta RGB del efecto base. Lo comprobé con blanco, negro y rojo en modo fijo. No activó el indicador de guardado de la tabla. No identifiqué una orden USB utilizable para ese recorrido ni un selector de posición lateral en ese mensaje.
- El tipo 7 sí se pudo generar desde el procesamiento RF de una orden del PC. En el estado ordinario ensayado transportó 21 niveles de 0 a 6. No modificó la tabla individual. En tres pasadas por cada uno de los 19 efectos base y en la rutina lateral normal no se observó lectura de esos niveles. Quedan otros estados internos sin probar.
- El tipo 5 tiene una opción que puede solicitar guardado de su propio cambio. Dejarla inactiva no canceló la solicitud pendiente del tipo 6.

Windows enumeró siete colecciones HID para `3794:B315`. El canal de control `FFFF:0002` ofrece informes Feature de 65 bytes. No apareció la colección estándar LampArray `0059:0001`. No identifiqué un segundo canal de iluminación genérico en estas interfaces. La posibilidad de un protocolo privado no documentado sigue abierta. [Referencia de Microsoft sobre LampArray](https://learn.microsoft.com/en-us/windows/apps/develop/devices-sensors/lighting-dynamic-lamparray)

## 4. ¿Se puede guardar nuestro barrido en el teclado?

**El dispositivo sabe generar movimiento de forma autónoma. No encontré una interfaz para enseñarle una secuencia nueva.** La [guía de Glorious](https://www.gloriousgaming.com/pages/guide-gmmk3-pro-he) describe las zonas y los controles de efecto, velocidad, color y brillo. El selector de efectos base del binario tiene 19 entradas fijas, incluido apagado, que coinciden en número con el [catálogo del proyecto](../protocol/lighting.go). No son 19 espacios para grabar animaciones.

En la rama ordinaria de las barras, el modo 0 deja actuar al efecto base, el 1 impone un color fijo y el 2 usa la intensidad de respiración compartida. Las 20 posiciones siguieron juntas los valores 0, 20, 50 y 100 %. No aparece un desplazamiento de tiempo individual que permita escalonarlas para crear el barrido.

**El ejemplo concreto.** En cada paso cambian dos LED a la misma altura. Entran diez pares de arriba abajo, luego se apagan diez pares también desde arriba. Cuando los dos lados están oscuros entra el siguiente color. Se probaron blanco, cian, violeta y naranja. A 200 ms por paso son 4 segundos por color y 16 segundos por vuelta.

- El [ensayo del codificador de la aplicación](synchronized_bars_test.go) verifica los dos cambios por paso. La [prueba de firmware](verify_b315.py) reprodujo 80 estados y comprobó los 1600 valores RGB en la matriz de barrido. Se ensayaron también los 30 índices candidatos en los modos fijo y respiración. Solo los 20 esperados afectaron a la rutina lateral.
- Tras guardar las barras completas de cada color, vacié la RAM simulada y ejecuté la carga desde el registro capturado. En los cuatro casos volvió una imagen. En ese registro no encontré tiempos, lista de pasos, bucle ni orden de reproducción. La prueba de dos estados consecutivos también recuperó únicamente el último.
- El [envío actual](../keyboard/perkey.go) acumula 2,40 segundos de espera por tabla. Serían al menos **192 segundos para una vuelta prevista en 16**, con 960 informes de iluminación. Las esperas del programa son distintas del tiempo del parpadeo y del límite de velocidad USB. Aun reduciéndolas, cada tabla procesada seguiría solicitando persistencia en la ruta estudiada.

### Diseño recomendado

**En la aplicación actual**, conservaría los 20 controles, reproduciría las animaciones propias en la vista previa y agruparía las ediciones estáticas antes de aplicarlas. Se puede omitir una tabla idéntica mientras sean fiables la conexión, el perfil y el último envío. Al reconectar o cambiar de perfil hay que invalidar esa comparación. Para el teclado usaría los efectos nativos si se necesita movimiento continuo hoy. Evitaría un bucle que pueda solicitar cinco guardados por segundo.

**Para reproducir desde el PC**, haría falta confirmar una orden temporal que acepte ambos lados en una sola actualización. Bastarían 60 bytes de color por estado para 20 RGB, o 30 si el teclado replica un lado. El firmware debería preparar el siguiente estado en RAM e intercambiarlo al terminar un barrido, conservar las teclas y la insignia y restaurar la configuración al salir. Son requisitos de diseño, no comandos descubiertos.

**Para reproducir sin PC**, la opción más sencilla para este efecto sería un programa nativo de llenado y vaciado. Bastaría guardar una vez la paleta, dirección, intervalo, sincronía y repetición. El propio teclado calcularía cada paso con un contador. Otra opción sería un reproductor general de secuencias. A RGB completo, 80 estados de 20 posiciones ocuparían 4800 bytes antes de los tiempos y metadatos. No se ha verificado el espacio libre de esta unidad. El formato actual no interpreta ese contenido.

**Para guardar sin parpadear**, la actualización del color debe poder terminar sin solicitar almacenamiento. El guardado explícito se haría al terminar la edición. Si también se exige refresco ininterrumpido durante esa escritura, habría que verificar que el controlador pueda mantener el barrido activo al programar memoria, por ejemplo con una rutina ejecutable desde RAM y un temporizador operativo o con un periférico autónomo. Un segundo búfer ayuda a presentar ambos lados juntos. Por sí solo no compensa la desactivación del temporizador.

**Verificación física pendiente.** Para distinguir una pausa de barrido de un reinicio del efecto, grabaría a cámara lenta una tecla fija, la insignia y las barras durante una sola edición lateral normal, correlacionada con los [tiempos de envío](../desktop/platform/frames.go). Compararía con una edición de zona. Una caída simultánea en la referencia fija apoyaría la primera explicación. Una captura óptica no determina cuántas veces se programó la memoria.

## 5. Evidencia técnica y reproducción

Los desplazamientos son de archivo y solo se aplican al paquete verificado. El [script](verify_b315.py) valida las huellas y ejecuta rutinas ARM Thumb con Unicorn 2.1.4. Simula el enlace serie, la disponibilidad de los periféricos y el almacenamiento. Ejecuta el manejador del barrido, interceptando las salidas físicas y retardos. Muestrea los colores digitales anteriores al difusor. No simula el brillo óptico, el tiempo de programación de memoria, los ciclos de desgaste ni el arranque completo. Las pruebas de recepción usan datos con relleno a cero en la zona que coincide con el estado del receptor en el modelo de RAM.

| Parte | Desplazamientos o datos |
| --- | --- |
| USB | Descriptores en `0x3A34` y `0x3A48`. El segundo contiene `3794:B315` y `0104`. |
| RF | Despacho `0x9D44`, configuración `0x8A0C`, guardado individual `0x8FBE`, mensaje de tabla `0xE7B8`, envío `0xE3F0`. |
| LED | Recepción `0x0AC4`, selección `0x09E6`, tabla `0x0838`, guardado `0x05BA`, carga `0x04E6`. Indicador en RAM `0x20022`. |
| Barrido | Vector en `0x00F4`, rutina `0x03F4`, llamadas `0x2CB6 → 0x2ADC → 0x6C2C`. Las 20 coordenadas empiezan en `0x8414`. |
| Temporizador y almacenamiento | `TIM_Cmd` en `0x1612`. Bit 4 de `0xF0C48` y puerto `0xF872C`. Pares de desactivación y reactivación de interrupciones en `0x763C / 0x7652` y `0x7668 / 0x7682`. |
| Efectos | Selector base `0x5422`, tabla fija `0x543C`. La tarea de guardado se llama desde `0x0340` en el bucle principal. |

Las referencias están en `bin/firmware-reference/GMMK3PROHE75WirelessANSI/`, fuera del instalador y del control de versiones. El segundo paquete tiene 233 728 bytes. Contiene `usb.bin` (15 252), `rf.bin` (129 120), `nordic.bin` (54 392) y `mled.bin` (34 576). El análisis de iluminación se concentró en RF y LED. Se inspeccionaron los descriptores de USB. No se emuló el firmware Nordic.

| Archivo local | SHA-256 |
| --- | --- |
| `1610-updater.zip` de la revisión coincidente | `CD195846CBDC44C6B18FE78AF753F30A82D0D36E129ECBB2B4F57FC76DB1DBC3` |
| `updater-reference.zip` inspeccionado como datos | `B599978EB14565396E604EB5E8315A2D1E508DD3936BD3EED24A3051C7E4C115` |
| `1610.zip` de la revisión anterior | `D6E19B2E83A58DEEF55D7C03482A2178AAFC8F3039DE3A46D362460453798395` |

Para repetir las pruebas desde la raíz del proyecto sin abrir el teclado ni ejecutar el actualizador, estos comandos de PowerShell usan el intérprete de Python instalado en este equipo y la caché de Go del proyecto.

```powershell
$env:PYTHONPATH = (Resolve-Path 'bin/firmware-analysis/lib').Path
& "$HOME\AppData\Local\Python\pythoncore-3.15-64\python.exe" -B research/verify_b315.py
$env:GOCACHE = Join-Path (Get-Location) 'bin\build-tools\go-cache'
go test -count=1 ./...
go -C desktop test -count=1 ./features/lighting/data ./features/lighting/domain
```
