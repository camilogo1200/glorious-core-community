# Animaciones personalizadas y parpadeo en el GMMK 3 PRO HE

> **Actualización.** El [análisis de la revisión B315](FIRMWARE_B315.md) confirma KBv104, RFv202 y LEDv104 en el teclado y encuentra un segundo paquete coincidente. Los resultados internos de este primer informe se conservan para la revisión anterior. En B315 cambian la página de activación RGB, la longitud del mensaje y el tratamiento de las barras.

**GMMK 3 PRO HE 75 % Wireless ANSI · USB 3794:B315 · Community 0.1.7 · CORE 2.1.24**

## Decisión

**Usaría los efectos incorporados para dar movimiento al teclado y reservaría las escrituras de colores individuales para cambios puntuales.** La aplicación puede calcular el barrido sincronizado que queremos. Falta demostrar que el teclado acepta esos cambios de manera continua sin interrumpir la iluminación ni guardar cada paso.

| Objetivo | Resultado | Confianza |
|---|---|---|
| Elegir un efecto del teclado y dejar que lo reproduzca | Funciona con efectos conocidos como Wave. El dispositivo genera el movimiento. | Alta |
| Crear una secuencia en el PC y verla en la vista previa | Viable. Se comprobaron los 80 estados de cuatro colores y la sincronía de ambos lados. | Alta |
| Subir una animación nueva que siga funcionando al cerrar la aplicación | No se identificó una interfaz para instalar una secuencia propia. | Sin confirmar en esta revisión |
| Mandar cada paso por cable desde el PC | Las posiciones se pueden controlar. El envío actual es demasiado lento para el movimiento solicitado y tiene indicios de persistencia en una revisión anterior. | Alta para el tiempo del programa, pendiente para el comportamiento interno actual |
| Atribuir el parpadeo a una causa única | El firmware de referencia contiene una pausa de refresco compatible con el síntoma. También hay estados intermedios posibles. | Hipótesis para la unidad física |

La inspección física se limitó a enumerar interfaces y consultar versiones y perfil. No se enviaron colores, efectos, cambios de perfil, comandos experimentales de iluminación ni actualizaciones de firmware. La aplicación y su base de datos quedaron sin cambios.

## 1. Qué versión se pudo comprobar

| Evidencia | Unidad conectada | Referencia pública del mismo modelo comercial |
|---|---|---|
| Identificador USB | `3794:B315` | `342D:E3D8` en el descriptor de `usb.bin`, desplazamiento `0x3530` |
| Versión USB | `bcdDevice 0104` y respuesta `KBv104` | `0103` en el descriptor y en el catálogo |
| Controlador RF | Respuesta `RFv202` | `200` en el catálogo |
| Controlador de luz | `LEDv104` en las pruebas anteriores. La consulta de esta sesión no se pudo validar. | `103` en el catálogo |

El dispositivo devolvió a la consulta LED `0xAE` la respuesta anterior de RF `0x80` o de perfil `0x85`. Se descartaron esas respuestas incluso tras reintentar. El código de respuesta no permite determinar por sí solo el motivo. Se conserva el dato de las [pruebas físicas anteriores](SIDE_LIGHTS.md#physical-check-on-ledv104), separado de las lecturas nuevas.

Comprobé el [catálogo de producción de Glorious](https://gloriouscore.nyc3.digitaloceanspaces.com/CORE2/versions-manifest.prod.json) y el [paquete 1610 del fabricante](https://nyc3.digitaloceanspaces.com/gloriouscore/Glorious_Core/GMMK3_HE/1610.zip). Los 232 140 bytes del ZIP coinciden con la copia analizada, incluida la huella SHA-256 registrada en el [inventario local](../desktop/FIRMWARE.md#how-core-gets-firmware). El código instalado de CORE agrupa varios identificadores USB bajo el mismo nombre y asigna a ese nombre el paquete 1610.

**La diferencia importa.** La prueba física permitió mover un punto por diez posiciones a cada lado. El mensaje interno que reprodujimos con el archivo antiguo solo transporta las posiciones 0 a 125. Excluye las laterales 128 a 147. Hay una diferencia funcional demostrada. La emulación explica un mecanismo posible, sin equiparar ambas revisiones. No instalaría ese paquete para hacer pruebas.

## 2. Qué se parece a un «commit»

Hay tres momentos distintos entre escoger un color y verlo en el teclado.

1. **Guardar en el PC.** Community guarda el estado deseado en SQLite. Espera 135 ms desde el último cambio para agrupar movimientos del selector. Al terminar el envío marca el estado como enviado. Esa marca local no confirma lo que apareció en los LED. Véanse [el servicio](../desktop/features/lighting/domain/service.go) y [el almacenamiento](../desktop/features/lighting/data/sqlite.go).
2. **Enviar al teclado.** Community comprueba el perfil activo. Según el cambio, envía un efecto de zona, la tabla completa de colores y modos individuales, o ambos en ese orden. Un cambio individual puede reenviar la tabla entera sin haber cambiado el color de las demás teclas. Véanse [la comparación de estados](../desktop/features/lighting/domain/model.go) y [la selección de envíos](../desktop/features/lighting/data/device.go).
3. **Aplicar dentro del dispositivo.** En la ruta individual conocida no aparece un comando final independiente que diga «guardar». En el firmware archivado, ciertas páginas de la tabla activan tareas internas. Esas tareas pueden iniciar la aplicación y el guardado sin otro comando del PC.

| Acción en Community | Informes de iluminación en un envío aislado | Esperas programadas del envío |
|---|---|---|
| Cambiar el color de un solo LED lateral activo | 9 páginas RGB y 3 de modos | 2,40 s |
| Apagar o reactivar ambas barras | 1 ajuste lateral y las 12 páginas | 2,95 s |
| Cambiar solo un ajuste de zona que no exige reenviar la tabla | 1 ajuste | 0,55 s |
| Reaplicar toda la iluminación | 2 ajustes de zona y 12 páginas | 3,50 s |

Son tiempos de ocupación de la ruta de envío. Parte de las esperas ocurre después del último informe. No miden la duración del parpadeo. Hay que añadir la comprobación de perfil, con 300 ms de espera por intento, el tiempo de acceso y, para una edición normal, la agrupación de cambios. Las pruebas de [envío simulado](../desktop/features/lighting/data/device_test.go) verifican los casos de 12 y 13 informes y la conservación de las teclas y la insignia.

En una captura local anterior de CORE, al elegir azul fijo se registró la orden de las teclas y 559 ms después la de los laterales. Se trata de otro ejemplo de actualización por etapas. Era un cambio de efecto de zona. Esa captura no registró el parpadeo descrito ni un cambio de un solo LED.

## 3. Por qué puede parpadear el teclado entero

Ejecuté las rutinas de los controladores RF y LED del ZIP en una CPU emulada. Sustituí el enlace serie y el almacenamiento por memoria de prueba. El [experimento reproducible](verify_lighting_commit.py) comprobó lo siguiente.

| Observación en la revisión archivada | Implicación |
|---|---|
| La página RGB de índice 6 y la página de modos de índice 2 activan la misma señal de actualización. Los índices empiezan en cero. | Hay dos puntos posibles de aplicación dentro de los 12 informes. |
| Si la tarea RF se procesa tras recibir todo, se obtiene un registro y un mensaje. Si se procesa por separado, primero se obtienen colores nuevos con modos anteriores y después colores y modos nuevos. | Se puede producir un estado intermedio. Los dos ensayos usan tiempos simulados. No establecen cuántas aplicaciones hace el teclado real. |
| La tarea RF prepara un registro de 512 bytes. El mensaje interno de tipo 6 tiene 509 bytes. Una segunda tabla idéntica vuelve a activar las solicitudes de guardado en el ensayo por etapas. | Repetir la misma información puede tener un coste aunque la imagen final sea idéntica. |
| Al recibir el tipo 6, el controlador LED desactiva el temporizador 1, escribe `0x3F` en el puerto utilizado por el barrido, solicita almacenar 512 bytes y reactiva el temporizador. La rutina de carga recupera los colores y modos del registro simulado. | Pausar el refresco durante la aplicación explicaría un destello global. No se midió la salida óptica ni la duración de una escritura física. |
| Una ruta alternativa que modifica el RGB de una sola tecla evitó la tarea de guardado RF en tres casos. Los tres volvieron a pasar por el mismo guardado LED y la misma pausa. | Reducir el número de bytes enviados por USB, por sí solo, no resuelve el problema. |
| Los ajustes de zona de teclas y laterales entraron en una rutina de configuración separada, con 14 bloques de 32 bytes. | Tampoco conviene asumir que una orden corta de zona equivale a un fotograma temporal. |

**Corrección de la hipótesis anterior.** En una tabla con el color ya cargado, dos bytes de modo podrían bastar para mover un punto. Eso solo describe los datos que cambian. En la imagen archivada, colores y modos comparten memoria temporal. Cuando probé enviar solo la última página de modos tras las páginas RGB, los primeros 112 bytes de modos procedían de los colores anteriores. Descartaría ese atajo en el teclado físico. Incluso si se conservasen los bytes correctos, quedaría sin resolver la pausa de refresco.

**Límite de la prueba.** Los registros de guardado, sus marcadores y la rutina de recarga aportan evidencia de una ruta persistente en el archivo. El emulador intercepta las llamadas de almacenamiento. No cuantifica escrituras reales en memoria flash, su desgaste ni el tiempo que permanecerían apagados los LED de esta unidad.

## 4. ¿Puede reproducir una animación nueva sin el PC?

Se puede elegir un efecto ya incluido y ajustar sus parámetros. La [guía del fabricante](https://www.gloriousgaming.com/pages/guide-gmmk3-pro-he) describe los controles de zona, efecto, velocidad, brillo y color. Guardar un perfil con esos valores y almacenar una secuencia de fotogramas son capacidades distintas.

En la revisión archivada, la rutina principal de efectos tiene 19 entradas fijas, incluido apagado. Las selecciones fuera del rango van a una salida predeterminada. El [codificador de efectos](../protocol/lighting.go) transmite un número de efecto y sus parámetros. El [codificador individual](../protocol/perkey.go) transmite RGB y modos de herencia, luz fija o respiración. En el controlador HE instalado de CORE no identifiqué un formato de animación con fotogramas, duración, bucles y una orden de reproducción.

Esto deja abierta la posibilidad de que la revisión conectada tenga otras funciones. No hay una base comprobada para ofrecer «guardar mi animación en el teclado». Tampoco hay evidencia de que cambiar de perfil rápidamente pueda sustituir una secuencia de iluminación sin afectar la configuración del teclado.

## 5. ¿Y si transmitimos el barrido por cable?

En tu efecto, ambos lados usan el mismo color y cambian juntos. Entran diez pares de LED, uno a uno desde arriba. Después salen diez pares en el mismo orden, incluido el estado totalmente apagado. El siguiente color empieza entonces.

| Magnitud | Resultado |
|---|---|
| Estados por color | 20 |
| Ritmo del ejemplo de 4 segundos por color | 5 cambios por segundo, uno cada 200 ms |
| Tiempo mínimo con las esperas del envío individual actual | 48 segundos por color, 192 segundos para cuatro colores |
| Diferencia con el objetivo | El envío tendría que completarse al menos 12 veces más rápido |
| Informes de iluminación para los 80 pasos con la ruta actual | 960, sin contar la preparación, el perfil ni la restauración |
| Volumen teórico para 5 pasos por segundo | 3 900 bytes de informes HID por segundo, antes de la sobrecarga USB |

La [comparación de los 80 estados](synchronized_bars_test.go) mantuvo los 20 LED en modo fijo y usó negro para las posiciones apagadas. En cada paso cambiaron solo dos posiciones, una por lado. La página RGB 7 cambió 80 veces y la 6 cambió 24 veces. No hubo cambios de modo, teclas ni insignia. **104 páginas diferentes entre estados no significan que se puedan enviar 104 páginas sueltas.** El receptor puede exigir una tabla completa o activar tareas al recibir determinadas páginas.

El tiempo de 2,40 segundos procede de las pausas de [Community](../keyboard/perkey.go) y de CORE por cable. Son 750 ms iniciales, nueve pausas de 150 ms y tres de 100 ms. No es una medición de la velocidad máxima de USB. En el ensayo físico anterior de 20 colores pasaron 70 segundos entre el primer y último cambio, con 19 intervalos que incluían un segundo de espera intencionada cada uno. Al descontarla quedan aproximadamente 2,68 s por cambio con las verificaciones incluidas.

Windows enumeró siete colecciones HID de `3794:B315`. La colección del fabricante `FFFF:0002` ofrece informes de tipo Feature de 65 bytes, sin informe Output en esa colección. No apareció la colección estándar `0059:0001` de iluminación. Windows usa LampArray para iluminación dinámica. Una interfaz privada adicional o un controlador que traduzca el protocolo seguirían siendo posibilidades por investigar. [Especificación de USB-IF](https://www.usb.org/sites/default/files/hutrr84_-_lighting_and_illumination_page.pdf#page=3) · [Documentación de Microsoft](https://learn.microsoft.com/en-us/windows/apps/develop/devices-sensors/lighting-dynamic-lamparray)

## 6. Qué haría a continuación

1. **Para reducir los destellos al editar**, mostrar los cambios inmediatamente en la vista 3D y ofrecer una sola aplicación al terminar de elegir los colores. Comparar el contenido USB con el último envío confirmado en esa misma conexión y perfil para omitir duplicados. Conservar una opción explícita de reaplicar tras reconexión. Esto podría reducir la frecuencia del parpadeo, aunque cada aplicación individual todavía podría producirlo.
2. **Para identificar la causa en esta unidad**, correlacionar una grabación a cámara lenta de una edición normal con las marcas de tiempo de [actividad USB de Community](../desktop/platform/frames.go). Comparar un cambio individual con un cambio de efecto de zona y observar una tecla fija que no se haya editado. Un apagón de esa tecla sería evidencia de una interrupción global. Un reinicio de Wave sin apagón apuntaría a un cambio de fase. El vídeo por sí solo no demostraría una escritura en flash.
3. **Para habilitar animaciones propias**, buscar documentación o firmware de la revisión exacta que confirme un modo temporal en RAM. La pregunta clave para Glorious es si existe una actualización RGB de los 20 LED por USB que mantenga el refresco activo y no guarde el perfil, qué cadencia admite y cómo se abandona ese modo. Si existe, convendría usar un reproductor separado del editor, conservar solo el fotograma más reciente y restaurar el estado al detenerse.
4. **Criterio para una prueba futura**, una vez acreditado ese modo temporal, verificar primero una secuencia corta a cinco pasos por segundo. Ambos lados deben coincidir, las teclas y la insignia deben permanecer estables y el perfil original debe recuperarse. Una prueba sin parpadeo visible tampoco garantiza por sí sola que no haya persistencia.

## Apéndice técnico y reproducción

Las direcciones siguientes son desplazamientos de archivo de la imagen verificada. En RF, el despacho está en `0x9904`, los manejadores RGB y de modos en `0x9624` y `0x95D8`, la tarea de guardado en `0x8B8C` y la preparación del mensaje en `0xE38A`. En LED, el manejo del mensaje está en `0x0830`, el guardado en `0x05B4`, la recarga en `0x04E6`, el control del temporizador en `0x160A`, el barrido en `0x2DCE` y el selector de efectos en `0x54CE`.

La siguiente reproducción trabaja fuera del dispositivo con el archivo de referencia y las dependencias locales ya disponibles. Las pruebas de Go usan el codificador y dispositivos simulados.

```powershell
$env:PYTHONPATH = (Resolve-Path 'bin/firmware-analysis/lib').Path
python -B research/verify_side_lights.py
python -B research/verify_lighting_commit.py
go test -v ./research ./protocol
go -C desktop test ./features/lighting/data ./features/lighting/domain
```

La [utilidad de consulta de versiones](lightinginfo/main.go) queda separada de esas pruebas. Es la única parte nueva que abre el teclado físico. Solo enumera las interfaces y consulta perfil y versiones. La aplicación distribuida conserva sus comandos y sus tiempos originales.
