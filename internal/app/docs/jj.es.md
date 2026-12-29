## Primeros pasos

### En qué se diferencia de Git

| En Git | En jj |
| --- | --- |
| Se preparan los archivos y después se confirman. | No hay área de preparación. La copia de trabajo ya es un cambio, marcado **@**. |
| Las ramas avanzan solas. | Los **marcadores** no avanzan al hacer un commit. Debes moverlos tú. |
| Reflog | **Registro de operaciones**: cualquier operación se puede deshacer. |
| Hash del commit | Un **ID de cambio** que no varía al reescribir el cambio. |

La insignia **Jujutsu-repo** de la barra de título indica que el repositorio se lee con jj. Instala jj antes.

### Una sesión típica

1. Edita archivos. Aparecen en **Cambios**; jj ya los ha registrado en **@**.
2. Escribe lo que estás haciendo y pulsa **Editar descripción** (`jj describe`).
3. Cuando termines, pulsa **Commit** (`jj commit`). jj crea un cambio vacío sobre el que acabas de completar.
4. En **Historial**, haz clic derecho en el cambio que acabas de completar, debajo de **@**. Elige **Mover marcador aquí** y selecciona tu marcador. Si necesitas uno nuevo, elige **Crear marcador**.
5. En **Marcadores**, haz clic derecho en el marcador, elige **Enviar marcador** y selecciona el remoto.

¿Cambias de opinión en cualquier paso? Abre **Registro de operaciones** y pulsa **Deshacer**.

## Trabajar en un cambio

### Describir y confirmar

**Cambios** muestra el cambio de la copia de trabajo. La descripción puede tener cuerpo.

- **Editar descripción** la actualiza y sigues en el mismo cambio.
- **Commit** termina el cambio y empieza otro.
- Para terminar solo un archivo, haz clic derecho y elige **Confirmar solo este archivo**. El resto pasa al cambio siguiente.

Si la copia de trabajo cambia mientras tienes un borrador, elige **Usar el borrador para el cambio actual** o **Restablecer**.

### Mover, separar o descartar una parte

Abre la diferencia de un archivo, pulsa **Seleccionar cambios** y elige un bloque o algunas líneas:

- **Mover** incorpora la selección al cambio que aparece debajo (`jj squash`).
- **Separar** crea un cambio independiente con su propia descripción a partir de la selección (`jj split`).
- **Descartar** elimina la selección. Puedes recuperarla con Deshacer en el registro de operaciones.

No está disponible para archivos renombrados o en conflicto.

### Empezar o editar otro cambio

Haz clic derecho en un commit de **Historial** o **Grafo**:

- **Crear cambio encima** (`jj new`)
- **Editar este cambio** lo convierte en la copia de trabajo (`jj edit`)
- **Editar descripción**
- **Insertar cambio antes** o **Insertar cambio después** en medio de una cadena

## Reescribir la historia

### Reescribir cambio

Haz clic derecho en un commit y abre **Reescribir cambio**. Cada opción muestra lo que tocará antes de confirmar.

| Acción | Qué hace |
| --- | --- |
| **Rebase del cambio** | Lo mueve sobre otro cambio; **Mover también los descendientes** arrastra lo que hay encima. **Segundo padre** lo convierte en una fusión. |
| **Combinar con el padre** | Lo une al cambio de abajo. |
| **Dividir cambio** | Lo divide en dos, por archivos. |
| **Restaurar archivos del padre** | Devuelve los archivos elegidos a la versión del padre. |
| **Abandonar cambio** | Lo elimina. Sus descendientes pasan al padre. |
| **Duplicar cambio** | Lo copia. |
| **Absorber en los ancestros** | Lleva cada edición al cambio que escribió esas líneas por última vez. |
| **Simplificar padres** | Quita padres redundantes de una fusión. |

**Historial de evolución** enumera las versiones anteriores. Los cambios inmutables no se pueden reescribir.

### Más herramientas

- En **Cambios** puedes descartar un archivo, los marcados o todos, y añadir un archivo nuevo a `.gitignore`.
- **Revertir el cambio** añade un cambio que deshace otro. **Mover las ediciones a otro cambio** lleva archivos enteros a cualquier cambio (`jj squash --from --into`).
- El rebase puede colocar un cambio antes o después de otro, o mover toda la rama.
- **Parte de este archivo**, en un archivo de un cambio anterior, mueve, separa o descarta un fragmento o las líneas seleccionadas.
- **Autor y firma** cambia el autor, la fecha y la firma. **Combinar las versiones divergentes** ejecuta `jj converge`.
- **Ejecutar en este cambio** prueba o reescribe cambios con un comando, ejecuta `jj fix` o busca el cambio que rompió algo (`jj bisect run`). Ejecuta solo comandos de confianza.
- Con dos commits seleccionados, **Comparar lo que hacen los dos cambios** muestra `jj interdiff`.
- El menú de la insignia tiene **Enviar los marcadores seguidos**, **Enviar todos los marcadores**, **Ir al cambio padre**, **Ir al cambio hijo**, **Renombrar el espacio de trabajo** y **Eliminar el espacio de trabajo y su carpeta**. Esta última borra archivos para siempre.
- **Resolver los conflictos aquí** resuelve por partes un conflicto de dos lados.
- El filtro de commits acepta un revset en **Avanzado: revset de jj**.

### Paralelizar

Selecciona varios commits y elige **Acciones en lote → Paralelizar** para que sean hermanos en vez de una cadena.

Para fusionar cambios, selecciónalos igual y elige **Acciones en lote → Nuevo cambio de fusión** (`jj new A B`).

### Deshacer y volver atrás

**Registro de operaciones** sustituye al reflog. Selecciona una fila para ver el repositorio en ese momento.

- **Deshacer** y **Rehacer** permiten recorrer las últimas operaciones.
- Haz clic derecho en una operación y elige **Revertir esta operación** para deshacer solo lo que hizo.
- **Restaurar el repositorio a este punto** devuelve todo a ese momento.

## Marcadores y compartir

### Traer lo que hicieron otros

Pulsa **Fetch** (`jj git fetch`). En un marcador remoto, clic derecho: **Seguir marcador** o **Dejar de seguir el marcador**.

### Mover y enviar un marcador

- En un commit: **Crear marcador** o **Mover marcador aquí**.
- En un marcador: **Avanzar el marcador a @** o **Mover marcador a @**. Justo después de pulsar **Commit**, **@** es un cambio vacío sin descripción y jj no lo enviará. Usa **Mover marcador aquí** en el cambio que acabas de completar.
- Para publicar: clic derecho, **Enviar marcador** y el remoto. El diálogo muestra primero la simulación; revisa los commits que se añaden o se eliminan.
- Sin marcador: clic derecho en el cambio terminado y **Enviar este cambio**. jj crea un marcador con el nombre del cambio (`jj git push --change`).

Un marcador en conflicto ofrece **Elegir destino del marcador**.

### Eliminar u olvidar

- **Eliminar marcador** lo quita aquí. El marcador remoto rastreado queda como **Pendiente de eliminación**: haz clic derecho en él y elige **Eliminar en el remoto** para borrarlo también allí.
- **Olvidar marcador** solo lo quita en local.
- **Renombrar marcador** cambia su nombre.

## Conflictos

### Resolver un cambio en conflicto

jj guarda los conflictos dentro del cambio en lugar de detenerse, así que puedes seguir y resolverlos después. Los archivos en conflicto aparecen marcados en **Cambios**. Con clic derecho puedes editar los marcadores de conflicto, quedarte con un lado o ejecutar la herramienta de fusión configurada en `ui.merge-editor`.

### Cambios divergentes

Un cambio marcado como **Divergente** tiene más de una versión visible, normalmente porque se reescribió en dos sitios a la vez. Compáralas, conserva una y elige **Reescribir cambio → Abandonar cambio** en las demás.

## Espacios de trabajo y archivos

### Espacios de trabajo

La insignia **Jujutsu-repo** abre un menú: **Añadir espacio de trabajo**, **Abrir en una pestaña nueva**, **Olvidar espacio de trabajo** (los archivos se quedan en disco). Si otro espacio de trabajo reescribió tu cambio, elige **Actualizar copia de trabajo obsoleta**.

### Archivos

- En el menú de la insignia, **Rutas dispersas** permite elegir qué conserva la copia de trabajo.
- **Dejar de rastrear**, en un archivo modificado, funciona si una regla de ignorados lo cubre.
- En un archivo ignorado del **Editor**, **Seguir el archivo** empieza a rastrearlo.
- El mensaje **Advertencia de jj** indica que jj omitió un archivo, por ejemplo porque era nuevo y muy grande. El commit puede completarse sin incluirlo.

## Git y jj juntos

### Cambiar de uno a otro

En un repositorio con `.jj` y `.git`, elige **Abrir con Git** en el menú de la insignia; la insignia cambia a **Git-repo**, desde donde puedes volver a jj. jj deja HEAD desacoplado: cambia a una rama antes de confirmar con Git y resuelve en jj los conflictos de jj. Un repositorio solo con `.jj` siempre usa jj.

### Activar jj en un repositorio Git

Ejecuta **Configurar jj aquí** desde la paleta de comandos o marca **Configurar jj junto a Git** en el formulario de clonación.

### Qué cambia aquí

**Stash**, **Árboles de trabajo** y **Submódulos** se ocultan, y se desactivan las escrituras de ramas y del índice de Git. Las acciones de etiquetas siguen funcionando. **Diagnóstico de jj**, en el menú de la insignia, muestra la versión y los ajustes que necesita la aplicación.

**Incidencias** y **Pull Request** funcionan como en Git: comenta, aprueba, fusiona y cierra en el servidor. Lo que cambia ramas locales de Git, como **Actualizar rama**, necesita la vista de Git. **Nueva pull request** abre en el navegador el formulario de GitHub o GitLab, para un marcador ya enviado.
