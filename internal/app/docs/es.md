## Lo más destacado

Estas son las funciones que conviene recordar. En los capítulos siguientes encontrarás los detalles.

### La historia de solo unas líneas

Selecciona líneas en el **Editor**, haz clic derecho y elige **Historial de estas líneas**, o ejecuta **Buscar historial de líneas** en la paleta de comandos y elige archivo y líneas, o pega `path/to/file.go:12-30`. Obtienes solo los commits que cambiaron esas líneas, cada uno con su cambio. Responde "por qué este código es así" antes que hacer blame de todo el archivo.

### Buscar el historial de un archivo

Ejecuta **Buscar el historial de un archivo** en la paleta de comandos, o escribe `^` en ella, y elige un archivo: todos los commits que lo cambiaron, cada uno con su diff, también los anteriores a un cambio de nombre.

### Buscar en el código cambiado

**Buscar cambios de código** encuentra los commits que añadieron, modificaron o eliminaron un fragmento. Pega una línea o varias; las diferencias de espacios se ignoran salvo que pidas lo contrario, y puedes limitar la búsqueda a una ruta, que se sigue a través de los cambios de nombre.

### Preparar y descartar por línea

Haz clic en los números de línea del diff para preparar, descartar o copiar solo esas líneas. Así podrás separar dos cambios independientes en dos commits.

### Editar dentro del diff

¿Ves un problema al revisar el diff? Corrígelo ahí mismo y pulsa `Cmd/Ctrl+S`.

### Saber de los conflictos antes de fusionar

El diálogo de fusión muestra qué archivos tendrían conflictos sin modificar el árbol de trabajo.

### Commit en la rama equivocada

Haz clic derecho en la rama actual y elige **Mover commits sin publicar a una rama nueva**.

### Deshacer errores

`z` deshace, `Z` rehace. El **Diario de seguridad** guarda además las líneas descartadas y el estado anterior a un reset hard.

### Una paleta para todo

Pulsa `Cmd/Ctrl+Shift+P` para buscar comandos, ramas, commits, archivos y repositorios.

### Parches personalizados

Extrae archivos, bloques o líneas de cualquier commit anterior sin reescribir el historial.

### Avisos sobre secretos y archivos grandes

La aplicación avisa antes de hacer el commit si detecta una clave privada, un token, un archivo `.env` o un archivo de más de 10 MB.

### Varias cosas a la vez

Los **árboles de trabajo** permiten varias ramas a la vez.

### Git y jj

También puedes trabajar con repositorios jj. Si jj y Git comparten el directorio de trabajo, cambia de uno a otro desde la barra de título.

## Primeros pasos

lazygitGo es un cliente Git de escritorio: historial, diffs y conflictos visuales, y todo se puede hacer con el teclado. Necesita Git instalado.

### Abrir un repositorio

| Para | Haz esto |
| --- | --- |
| Abrir un repositorio local | En Inicio, pulsa **Seleccionar carpeta** o elige un repositorio reciente |
| Otra pestaña | `Cmd/Ctrl+T` |
| Clonar un remoto | **Clonar repositorio** en Inicio, o pulsa `C` |
| Abrir una carpeta normal | Ábrela como un repositorio. Se abre en el **Editor** y te ofrece **Inicializar Git**; no se crea nada a menos que aceptes |
| Trabajar en un Linux remoto | **SSH o Docker** en Inicio; después, elige o edita un perfil |
| Ver varios repositorios | **Mesa de trabajo** en Inicio |
| Desde una terminal | `lazygitgo .` o `lazygitgo "path/to/repository"` |

Con **Retomar mi espacio de trabajo** en **Configuración → Comportamiento**, al iniciar la app se reabren los repositorios que estaban abiertos, cada uno en su última página con los mismos filtros, la selección y la posición de desplazamiento. Está activado de forma predeterminada. El tamaño y el plegado de los paneles se recuerdan siempre.

En macOS, si falta el comando `lazygitgo`, ejecuta **Instalar el comando de terminal lazygitGo** desde la Paleta de comandos.

### Tres entradas que conviene recordar

1. **Paleta de comandos** `Cmd/Ctrl+Shift+P`: casi todas las acciones están aquí.
2. **Menús contextuales** (teclado: `Shift+F10`): archivos, commits y ramas tienen el suyo.
3. **Lista de atajos** `F1`: completa y con búsqueda. `?` muestra solo la página actual.

## La ventana

### Barra de título

Nombre, rama y estado, con botones de paleta, Fetch, Pull, Push, actualizar, editor externo, tema y configuración. Sin remoto, Pull y Push están desactivados; añade uno en la sección de remotos de la página Ramas.

### Barra lateral

Resumen, Editor, Cambios, Historial, Grafo, Ramas, Stash, Etiquetas, Árboles de trabajo, Submódulos, Reflog, Diario de seguridad, Comparar refs, Pull Request, Incidencias y Terminal.

- Las teclas `1`–`9` y `0` saltan entre ellas.
- Elige las visibles en **Configuración → Espacio de trabajo → Secciones del espacio de trabajo**.

### Barra de estado

- A la izquierda, haz clic en el distintivo de la carpeta para copiar la ruta. Las rutas largas se abrevian. Pasa el puntero por encima para verlas completas. Si falla una acción, aparece una línea; haz clic en ella para ver la salida completa.
- A la derecha: uso de recursos y tareas en curso; después terminal, actividad y recuperación, configuración de Git, atajos de teclado, documentación (la brújula) y registro de comandos. Pulsa la cifra de memoria para ver el detalle, con la memoria de CPU y la de GPU por separado. Allí, **Actualización de la barra de estado** puede ser **Con la actividad** (menos memoria en reposo) o **En vivo**.

Clic derecho para ocultar o restaurar botones.

### Pestañas

Una por repositorio. `Cmd/Ctrl+W` cierra; `Ctrl+Tab` / `Ctrl+Shift+Tab` cambian.

## Paleta de comandos y teclas

### Paleta de comandos

Pulsa `Cmd/Ctrl+Shift+P`, escribe y pulsa `Enter`. Un comando destructivo solo abre su confirmación. `Ctrl+B` fija un comando.

Usa estos prefijos para buscar otros elementos:

| Prefijo | Busca |
| --- | --- |
| `>` | Solo comandos |
| `@` | Ramas locales y remotas; Enter cambia a esa rama |
| `#` | Commits por mensaje, hash, autor, rama y ruta, p. ej. `#fix by:alice branch:main` |
| `/` | Archivos cambiados y archivos indexados por el editor |
| `^` | Archivos, para abrir su historial |
| `%` | Pull requests cargadas en la página Pull Request |
| `~` | Repositorios recientes |
| `,` | Ajustes, por nombre |
| `!` | Comando de shell en la raíz del repositorio |

### Teclas generales

| Teclas | Acción |
| --- | --- |
| `p` / `P` | Pull / push |
| `z` / `Z` | Deshacer / rehacer (repositorios Git) |
| `F5` | Actualizar |
| `j` / `k` o flechas | Moverse en una lista |
| `/` | Buscar en la lista |
| `Tab` / `F6` | Moverse entre controles / paneles |
| `;` | Muestra una letra en cada botón y panel; púlsala para llevar allí el foco. `;1` barra lateral, `;2` lista, `;3` detalles, `;4` contenido, `;5` barra de herramientas. `Ctrl+;` funciona al escribir |
| `Enter` / `Y` | Responder a una pregunta. Si puede perderse trabajo, se confirma con `Y`; `Enter` queda en Cancelar |
| `t` | En un diff: alternar entre preparado y sin preparar |
| `Ctrl+,` | Configuración |
| `Ctrl+L` | Registro de comandos |
| `:` | Comando puntual |
| `Esc` | Cerrar o volver |

Mayúscula significa **Shift + letra**. Las teclas siguen al panel con el foco. Cámbialas en **Configuración → Comandos** y en la lista de atajos.

## Hacer commits

Abre **Cambios**: archivos preparados y sin preparar, con el diff al lado.

### El flujo básico

1. `Space` prepara el archivo elegido o lo quita de preparados; `a` prepara todo.
2. `c` abre el formulario.
3. `Ctrl+Enter` hace el commit; `A` enmienda el último con lo preparado.
4. `P` publica.

### Solo algunas líneas

Haz clic en los números de línea del diff (Shift+clic para un rango) y pulsa **Preparar**. O pulsa `m` para **Seleccionar cambios** y trabaja bloque a bloque o línea a línea: prepara, descarta (con confirmación) o copia como parche.

### Editar en el diff

Haz clic en el código del lado nuevo de un diff sin preparar y escribe. `Cmd/Ctrl+S` guarda, `Esc` sale.

### Otras acciones

| Teclas | Acción |
| --- | --- |
| `d` | Descartar cambios del archivo |
| `s` | Guardar en stash |
| `i` / `I` | Añadir a `.gitignore` / excluir en local |
| `b` | Blame |
| `e` | Abrir en el editor integrado |
| `y` / `Y` | Copiar ruta relativa / absoluta |
| `r` / `R` | Marcar revisado / siguiente sin revisar |
| `Alt+J` / `Alt+K` | Siguiente / anterior archivo con cambios |
| `Ctrl+I` / `M` | Aplicar un archivo de parche / parche de correo |

Al marcar varios archivos aparece la barra de lote.

El menú `⋯` de Cambios agrupa el resto: **Commit**, **Stash**, **Parches y descargas**, **Limpiar y descartar** y **Secciones y archivos**.

Si entre lo preparado hay algo que parece una clave o un token, un archivo `.env` o un archivo de más de 10 MB, se te pregunta antes de hacer el commit.

### El nombre y el correo correctos

En **Ajustes → Identidades de Git** puedes dar a una carpeta (`~/work`) o a un servidor (`gitlab.com`, `gitlab.com/team`) su propio nombre, correo y clave de firma. Tras revisar los cambios, las reglas se guardan en tu propia configuración de Git, así que la terminal también las sigue. Las reglas por servidor necesitan Git 2.36 o posterior. Las claves SSH no se modifican.

Haz clic en tu nombre al pie de la barra lateral para ver con qué identidad hace commits este repositorio y por qué, o para elegir otra solo para él. Si el correo no encaja con el servidor del repositorio, un aviso sobre el mensaje del commit ofrece la correcta.

### Absorber los cambios preparados

¿Corriges algo que un commit anterior hizo mal? Prepara la corrección y elige **Absorber los cambios preparados** en **⋯ → Commit** o en la paleta de comandos. La vista previa muestra el commit que tocó por última vez las líneas de cada bloque; puedes enviarlo a un commit más reciente o dejarlo preparado. Solo se ofrecen commits sin enviar salvo que marques **Incluir commits enviados (requiere push forzado)**. Los archivos del disco no cambian y se puede deshacer.

### Dividir los cambios en varios commits

¿Hiciste varias cosas a la vez? Elige **Dividir en varios commits** en **⋯ → Commit** o en la paleta de comandos. Los archivos se agrupan por su nombre y por lo que antes se confirmó junto. Mueve archivos entre commits, únelos, reordénalos o deja algo fuera, escribe los mensajes y créalos todos de una vez. Si hay algo preparado, solo se divide eso. Cada archivo va entero en un solo commit.

### Plegar un diff por función

El botón **Plegar los diffs por función**, sobre un diff, muestra cada función modificada como una línea con su nombre y sus líneas añadidas y quitadas. Haz clic en ella para leer los cambios. Funciona con los lenguajes habituales; los cambios fuera de una función siguen visibles.

## Historial y grafo

- **Historial**: commits de la rama actual, con archivos y diffs.
- **Grafo**: el grafo de ramas, de la actual o de todas.

Los archivos que abres quedan como pestañas sobre el diff: un clic muestra la vista previa y un doble clic la conserva. **Modo zen**, el botón de arriba a la derecha del diff, lo muestra solo en una ventana grande. Desactiva **Configuración → Comportamiento → Mostrar pestañas sobre los diffs** para tener más espacio.

Los tipos de commit, como `feat:` y `fix:`, se muestran como etiquetas de color. Si tu equipo escribe los títulos a su manera, añade tus etiquetas en **Configuración → Comportamiento → Etiquetas de commit propias → Gestionar etiquetas de commit**: indica con qué empiezan los títulos, como `MR!`, escribe la etiqueta y elige su color. Ahí también puedes cambiar el comienzo, el texto y el color de los tipos reconocidos. Cada etiqueta se puede activar o desactivar por separado.

Filtra por mensaje, autor, rama y ruta. Guarda las combinaciones que uses a menudo en **Filtros guardados**. Con **Buscar cambios de código** puedes buscar directamente en el código añadido o eliminado.

**Buscar cambios de código** ignora los espacios por defecto (desactiva **Ignorar espacios en blanco** para una coincidencia exacta), admite varias líneas pegadas y, con una ruta, sigue el archivo a través de los cambios de nombre. También busca en archivos UTF-16 y con codificaciones antiguas. Una lista de commits filtrada guarda como máximo 100 000 filas. Al superarlas aparecen **Cargar más recientes** y **Volver a los más recientes**.

### Reescribir la historia

Elige un commit y pulsa una tecla, o usa su menú. Todo se confirma antes.

| Teclas | Acción |
| --- | --- |
| `r` | Cambiar el mensaje |
| `e` | Pausar en el commit, editar y **Continuar** |
| `s` / `f` | Squash / fixup en el anterior |
| `F` / `S` | Crear fixup / aplicar fixups |
| `d` | Eliminar |
| `Ctrl+J` / `Ctrl+K` | Reordenar |
| `t` | Revertir |
| `C` y luego `V` | Copiar commits y hacer cherry-pick |
| `n` / `T` | Rama / etiqueta desde aquí |
| `Space` | Cambiar a este commit |
| `y` | Copiar el hash |

Selecciona varios con casillas o `Ctrl+Space` y usa **Acciones en lote**. Para reescribir, los commits deben ser consecutivos y estar en la rama actual.


**Cambiar fechas**: en el menú contextual, o en **Acciones por lotes** para una serie. Mueve las fechas una cantidad (`+2h`, `-1d 3h`), fija una hora o reparte la serie con un intervalo fijo. Eliges la fecha de autor, la de commit o ambas. Antes de cambiar nada ves qué afecta: los commits de arriba reciben hashes nuevos, una rama ya publicada necesita force push, las etiquetas y otras ramas se quedan en los commits antiguos y se pierden las firmas.
### Bisect

Haz clic derecho en un commit que presente el problema e indica una revisión en la que todo funcione. Tras probar cada commit, elige **Bueno** (`g`), **Malo** (`b`) u **Omitir** (`k`). Pulsa `R` para terminar y volver a la revisión inicial.

Para automatizar las pruebas, escribe un comando en **Comando de prueba** y pulsa **Ejecutar pruebas**. El código de salida 0 indica que el commit es bueno, del 1 al 124 que es malo y el 125 que se debe omitir. Cualquier otro código detiene las pruebas. Usa solo comandos de confianza, ya que se ejecutan en la raíz del repositorio al cambiar de revisión.

### Parche personalizado

`Ctrl+B` sobre un commit o un archivo histórico lo añade al parche personalizado. `B` permite revisarlo; después, expórtalo, aplícalo al árbol de trabajo o envíalo a otro. El historial no se reescribe.

### Comparar dos revisiones

Abre **Comparar refs** (o `W`) y elige dos ramas, etiquetas o commits.

Los campos muestran las referencias usadas hace poco y buscan commits por título. **Árbol de trabajo** compara los archivos tal como están, con los cambios sin confirmar. El botón del ojo marca un archivo como revisado hasta que cambie. **Ya aplicado** señala un commit cuyo cambio ya está en el otro lado. El botón de filtro sobre los commits busca en un lado por mensaje, autor, ruta y fecha.

### Historia de archivos y líneas

El menú de un archivo ofrece historial y blame. En el editor, selecciona líneas, haz clic derecho y elige **Historial de estas líneas**.

**Historial de la función**, en el menú contextual del editor, muestra los commits que cambiaron la función donde está el cursor, sin seleccionar líneas. En un historial de líneas, **Antes de moverse** marca un commit que cambió el código antes de moverlo o copiarlo aquí, y **Quizá relacionado**, uno al que blame atribuye solo una o dos líneas. Blame omite los commits de `.git-blame-ignore-revs`.

## Ramas, remotos y etiquetas

### Ramas

| Teclas | Acción |
| --- | --- |
| `Space` | Cambiar de rama |
| `n` | Rama nueva |
| `M` | Fusionar en la actual |
| `r` | Rebase de la actual sobre ella |
| `f` / `F` | Fast-forward / forzar checkout |
| `R` | Renombrar |
| `d` | Eliminar |
| `u` | Quitar upstream |
| `Shift+G` | Abrir su pull request en el navegador |

**Rama nueva** permite elegir la rama de partida y después cambia a la nueva. Desmarca **Cambiar a la nueva rama** para crearla sin salir de la actual.

Se puede fusionar por defecto, solo fast-forward, con commit de fusión o squash. Antes de confirmar, el diálogo indica si es posible un fast-forward y qué archivos tendrían conflictos (Git 2.38 o superior).

El menú contextual de una rama ofrece otras opciones.

- Si hiciste un commit en la rama equivocada, elige **Mover commits sin publicar a una rama nueva** en la rama actual.
- **Hacer rebase sobre el último commit (con copia de seguridad)** guarda una copia de la rama actual y la actualiza a partir de su rama base.
- **Copia de seguridad** crea una copia de la rama con otro nombre sin cambiar de rama.

En la parte superior de la lista, **Seleccionar varias ramas** permite eliminar varias ramas locales o remotas a la vez. Con **Sincronizar la pila de ramas** puedes revisar y actualizar en conjunto las ramas apiladas. Cuando una rama se queda sin upstream, aparece **Eliminar ramas cuyo upstream ya no existe**.

Cuando el remoto tiene commits que tú no, la ventana de push ofrece **Comparar versiones antigua y nueva**: qué haría un push forzado con cada commit del remoto.

### Remotos

En el encabezado **Remoto** de la página Ramas, un botón añade un remoto; el menú `⋯` permite hacer fetch, editar, abrir o eliminar cada uno.

Si el repositorio aún no tiene remoto, el botón **Fetch** se pone rojo; púlsalo para añadir uno.

En una rama remota, pulsa `Space` y confirma para pasar al estado de HEAD separado. Si quieres trabajar en una rama local, elige **Hacer fetch y cambiar de rama** en el menú. Pulsa `u` para establecer la rama remota como upstream.

La aplicación hace fetch en segundo plano cuando está inactiva; configura el intervalo y la poda en **Configuración → Comportamiento**.

### Etiquetas

`n` crea, `d` elimina, `P` publica la elegida, `A` publica todas. Admite selección múltiple.

## Stash, árboles de trabajo y submódulos

### Stash

`s` en Cambios. En **Stash**: `Space` aplica, `g` hace pop, `d` elimina, `r` renombra.

### Árboles de trabajo

Varias copias de un repositorio para trabajar en ramas en paralelo.

`n` nuevo, `Space` abrir, `e` editor externo, `t` terminal, `m` mover, `l` bloquear, `r` reparar, `p` podar, `d` quitar, `Shift+D` eliminar a la fuerza (se confirma aparte; revisa la ruta y los cambios sin commit).

**Enviar archivo al worktree** copia un cambio a otro árbol, comprobando conflictos antes de escribir.

**Nuevo árbol de trabajo** pide una carpeta, un punto de partida y, si quieres, una rama nueva. Además puede:

- **Mover** o **Copiar** los cambios sin confirmar del árbol actual al nuevo. Si no se pueden aplicar allí, se quedan donde están.
- **Copiar archivos ignorados** como `.env`, un patrón por línea. No se sobrescribe nada.
- **Ejecutar un comando** como `npm install` en un terminal del árbol nuevo.

Los patrones y el comando se recuerdan para el repositorio, y también los usa **Abrir en un nuevo árbol** de una rama. Las copias temporales o separadas, las carpetas parciales, el bloqueo y lo demás están en **Opciones avanzadas**.

**Fusionar en la actual** trae el trabajo confirmado del árbol a la rama extraída aquí.

**Eliminar** puede borrar la rama junto con el árbol. Antes avisa si se perderían commits ni fusionados ni enviados.

La página de un árbol muestra sus cambios sin confirmar, cuánto va por delante o por detrás y su tamaño en disco; **Comparar** lo enfrenta al árbol actual, incluidos los cambios sin confirmar.

### Submódulos

`n` añade, `u` actualiza, `d` elimina.

## Resolver conflictos

Cuando una fusión, un rebase o un cherry-pick genera conflictos:

1. Abre el archivo en conflicto en **Cambios**.
2. En cada bloque toma el actual, el entrante o ambos, compara con la base o edita.
3. Prepara cada archivo resuelto.
4. Pulsa **Continuar**, o **Abortar**.

| Teclas | Acción |
| --- | --- |
| `F7` / `Shift+F7` | Conflicto siguiente / anterior |
| `Alt+1` / `Alt+2` | Actual / ancestro |
| `Alt+3` / `Alt+4` | Entrante / ambos |
| `Alt+Z` | Deshacer la última elección |

Elige iconos, etiquetas o modo guiado en **Configuración → Comportamiento**.

**Recordar resoluciones de conflictos…**, en el menú `⋯` de Cambios, es el rerere de Git: activado, el mismo conflicto se resuelve como la vez anterior, por ejemplo al repetir un rebase. Revisa el archivo y márcalo como resuelto, o elige **Volver a mostrar el conflicto**.

## Deshacer y recuperar

- **Deshacer / rehacer**. Pulsa `z` para deshacer la última operación de Git que lo permita y `Z` para rehacerla. En jj, usa **Deshacer** y **Rehacer** en el **Registro de operaciones**.
- **Reflog**: consulta estados anteriores; crea una rama, haz checkout o restablece desde ellos.
- **Diario de seguridad**: registra pasos que se pueden deshacer. El nivel predeterminado, **Esencial**, cubre la preparación de cambios, las líneas descartadas, los resets hard y las acciones de continuar, omitir o abortar. **Completo** crea además un punto de restauración antes de casi todas las demás acciones, lo que puede ser lento en un repositorio grande. Cambia el nivel en su página o en Configuración.

La página **Diario de seguridad** reúne operaciones, puntos de control y archivos guardados en una sola línea de tiempo, con búsqueda y filtro. **Crear punto de control** guarda todo el trabajo actual sin cambiarlo.

Elige una entrada para ver ese momento antes de recuperar nada: la rama, lo que estaba preparado y en qué difiere cada archivo de ahora. Puedes deshacerlo todo, recuperar solo algunos archivos o crear una rama ahí. Los archivos funcionan como en un commit: arrastra el divisor, busca o filtra la lista y deja varios abiertos en pestañas.

No se puede deshacer si el repositorio ha cambiado desde entonces, para no sobrescribir trabajo más reciente.

El **registro de comandos** (`Ctrl+L`) guarda cada comando de Git y su salida. El **Centro de actividad** (`Cmd/Ctrl+Shift+A`) reúne comandos, tareas y avisos de todos los repositorios.

## Pull requests

GitHub, GitLab, Bitbucket y Gitea / Forgejo, incluidos servidores propios.

1. Abre **Configuración de Git** en la barra de estado, pulsa **Añadir servidor** en **Alojamiento Git** e indica el servidor, el proyecto y el token. Los tokens se guardan en el llavero del sistema. GitHub y GitLab pueden reutilizar tu sesión de `gh` / `glab`.
2. Abre **Pull Request** en la barra lateral para filtrar solicitudes y leer sus conversaciones, diffs y comprobaciones. Haz clic en una comprobación para leer su registro de CI o vuelve a ejecutar las fallidas.
3. `Shift+G` en una rama abre su solicitud en el navegador.

**Actuar.** En GitHub, GitLab, Gitea / Forgejo, Bitbucket y Gerrit puedes comentar, responder, aprobar, fusionar, cerrar, reabrir y marcar una solicitud como lista. También puedes elegir revisores, editar el título y la descripción, y actualizar la rama desde su destino.

**Revisar.** En **Cambios**, pulsa `+` junto a una línea, o arrastra sobre los números para elegir varias, y escribe. **Añadir a la revisión** guarda el comentario hasta que elijas **Terminar la revisión**, que los envía junto con tu veredicto: comentar, aprobar o pedir cambios. **Sugerir un cambio** pone las líneas en el comentario para que las reescribas; quien pueda escribir en la rama lo confirma con **Aplicar la sugerencia** (en Bitbucket Cloud, en su página web). Tu veredicto se puede retirar.

**Archivos.** Pega o suelta imágenes y archivos en cualquier comentario o descripción. GitHub acepta imágenes y vídeos; Gerrit y Bitbucket Cloud no aceptan archivos.

**Nueva pull request.** El diálogo muestra lo que entra en la solicitud, envía la rama si hace falta, rellena la plantilla del proyecto y ofrece un fork si no puedes enviar. En Gerrit, envía los commits a revisión.

**El código.** **Usar el código de esta solicitud** la activa, la abre en un worktree nuevo o la compara con su destino, también desde forks. Desde **Ramas** y **Comparar refs** llegas a la solicitud de una rama o creas una.

El token necesita permiso de escritura: `repo` en GitHub, `api` en GitLab, `write:repository` y `write:issue` en Gitea / Forgejo, y escritura en pull requests y repositorio en Bitbucket. Con un token de solo lectura, o en un repositorio archivado, la página explica por qué no se puede escribir.

## Jujutsu (jj)

Funciona tanto con repositorios que solo tienen `.jj` como con los que también tienen `.git`. Instala jj antes.

### Cambiar entre jj y Git

En un repositorio donde conviven Git y jj, la insignia **Jujutsu-repo** de la barra de título indica que estás usando jj. Elige **Abrir con Git** en su menú. La insignia cambiará a **Git-repo** y podrás usarla para volver a jj. La aplicación recuerda tu elección para cada repositorio. Los repositorios que solo tienen `.jj` siempre usan jj.

### Trabajo diario

- **Cambios** muestra el commit de la copia de trabajo `@`. No hay área de preparación. **Editar descripción** la modifica. **Commit** finaliza el cambio actual e inicia uno nuevo.
- Usa **Seleccionar cambios**, encima de la vista de diferencias, para mover bloques o líneas al cambio padre, separarlos en un cambio nuevo o descartarlos.
- En el menú de un commit, **Reescribir cambio** ofrece opciones como hacer rebase o squash, dividir, abandonar, duplicar y absorber.
- **Marcadores** sustituye a Ramas y **Registro de operaciones** a Reflog. Desde el registro puedes deshacer y rehacer operaciones.
- Para publicar, crea o mueve un marcador, elige **Enviar marcador**, revisa el resultado de la simulación y confirma el envío.

El menú de la insignia también permite gestionar los espacios de trabajo y las rutas dispersas, y consultar los diagnósticos de jj. Para añadir jj a un repositorio Git, ejecuta **Configurar jj aquí** desde la paleta de comandos.

## Editor y búsqueda

### Editor

- `Cmd/Ctrl+P` apertura rápida, `Cmd/Ctrl+S` guardar, `Cmd/Ctrl+W` cerrar la pestaña.
- Resaltado de sintaxis, servidores de lenguaje (**Configuración → LSP**), blame, vista previa y edición de Markdown.
- Clic derecho en el árbol para crear, renombrar o eliminar; arrastra para mover.
- Al renombrar o mover un archivo en el árbol se actualizan las importaciones que lo usan, si un servidor de lenguaje en ejecución lo admite.
- El **guardado automático** guarda un archivo modificado 3 segundos después de dejar de escribir. Desactívalo o cambia el retraso en **Configuración → Editor**.
- **Dar formato al guardar** y **Organizar los imports al guardar** (**Configuración → Editor**, desactivados al principio) ordenan el archivo que guardas con `Cmd/Ctrl+S`. El guardado automático deja el texto como lo escribiste.
- Al elegir una sugerencia se añade también el import que necesita, y **Corrección rápida** (clic derecho) ejecuta los comandos propios del servidor de lenguaje, si este los ofrece.
- Haz clic derecho en un símbolo para **Ir a la implementación**, **Ir a la definición del tipo**, **Buscar referencias** y **Mostrar la jerarquía de llamadas** (quién lo llama y a quién llama). `Ctrl+Shift+T` busca por nombre un símbolo de cualquier archivo. Los atajos se pueden cambiar en la configuración.
- Se respeta el `.editorconfig` del proyecto: sangría y ancho de tabulación mientras escribes, y finales de línea, espacios finales y salto de línea final al guardar con `Cmd/Ctrl+S`.
- Los servidores de lenguaje (**Configuración → LSP**) incluyen Java (requiere Java 25), Kotlin (requiere Java 17), Swift (viene con la cadena de herramientas de Swift) y Dart (viene con el SDK de Dart).
- Haz clic derecho en el código para **Dar formato al documento**; `Cmd/Ctrl+Alt+C` copia una referencia de línea.

### Escribir Markdown

Abre la vista previa de un archivo Markdown y elige **Editar en la vista previa de Markdown** para escribir en ella como en un documento.

- **Enlazar un archivo:** escribe `[[` y elige uno de los archivos Markdown del repositorio. Al hacer clic en el enlace, se abre. GitHub solo muestra los `[[enlaces]]` como enlaces en las wikis.
- **Nombrar a una persona o un día:** escribe `@`. Un autor cuya cuenta de GitHub no se conoce se escribe sin la `@`.
- **Ortografía:** desactivada al principio. Activa **Revisar la ortografía** con el engranaje de la barra del editor, o **Configuración → Editor → Revisar la ortografía en Markdown**, y las palabras mal escritas se marcan con los diccionarios del sistema; haz clic derecho en una para ver sugerencias.
- **Exportar como HTML**, en la barra de la vista previa, guarda el documento, con los cambios sin guardar, en un solo archivo con sus imágenes locales. Las imágenes de fuera del repositorio o de uno remoto no se incluyen.
- **Listas:** un elemento se mueve, copia y elimina con lo que tiene anidado. `Tab` y `Shift+Tab`, o arrastrar hacia los lados, cambian su nivel.
- **Imágenes y archivos:** arrástralos o pégalos, varios a la vez, y elige copiarlos junto al documento o enlazarlos donde están.
- **Las tablas** se pueden ordenar por una columna desde el menú de la tabla. Deja el puntero sobre un enlace para ver su dirección real.
- La vista previa de Markdown dibuja diagramas Mermaid, reproduce vídeos y sonidos enlazados con rutas relativas, pliega secciones y permite elegir el tamaño de fuente y la altura de línea.

### Buscar en el proyecto

`Cmd/Ctrl+Shift+F` en el editor, con distinción de mayúsculas y minúsculas, palabra completa, expresiones regulares y carpetas. La búsqueda usa Flit, el motor de índice integrado, que indexa automáticamente cada repositorio local. Excluye carpetas en **Configuración → Editor**. Los espacios SSH también se indexan: el índice se guarda en este equipo y no se instala nada en el host.

## Terminal y SSH

### Terminal

`` Ctrl+` `` o el botón de la barra de estado. Se acopla abajo, izquierda, derecha o arriba, con pestañas y divisiones; `Cmd+F` / `Ctrl+Shift+F` busca. Los shells siguen ejecutándose aunque esté oculta.

En la página **Terminales**, `Cmd+1`–`9` / `Ctrl+1`–`9` va a una pestaña y `Ctrl+1`–`9` / `Alt+1`–`9` a un espacio de trabajo (macOS / otros). Un subagente aparece debajo del agente que lo inició; haz clic en él para ver su terminal sobre la página. La flecha junto a **+** inicia un agente de código en una pestaña nueva. Fija un agente con la chincheta de su fila o con un clic derecho para mantenerlo arriba. Haz `Cmd`/`Ctrl`+clic en el ID de un terminal dentro del texto para ver ese terminal.

En macOS, `Cmd+←` / `Cmd+→` va al inicio o al final de la línea, `Option+←` / `Option+→` se mueve por palabras, `Cmd+⌫` borra hasta el inicio y `Option+⌫` una palabra. **Ajustes → Terminal → Tecla Option** indica si Option es Alt para los programas.

### Espacios SSH

Añade un perfil con **SSH o Docker** en Inicio: ssh-agent, clave privada o contraseña. Git, archivos y terminales se ejecutan en el host remoto. Una clave de host nueva debe confirmarse.

También puedes escribir una dirección en Inicio: `ssh://user@host/path`, `docker://container/path`, `podman://container/path` o, en Windows, `wsl://Ubuntu/path`. El comando `lazygitgo` acepta las mismas. Si el host no tiene perfil guardado, se abre el formulario ya rellenado.

También sirve un servidor Git privado al que solo llega la máquina remota. Abre **Configuración de Git**, cambia a esa máquina y en **Alojamiento Git** elige **Mi configuración guardada, desde esa máquina**. Cada repositorio guarda su elección. Los contenedores y WSL tienen la misma página.

Una insignia SSH con el nombre del perfil, junto al nombre del repositorio, indica que trabajas en un host remoto.

Los servidores de lenguaje también se ejecutan allí, por la misma conexión, tanto en espacios SSH como en contenedores. lazygitGo los busca en el `PATH` de tu shell en el host; si falta alguno, **Descargar** lo instala en `~/.local/share/lazygitGo` del host. Los de Go, npm, Python, Ruby y .NET necesitan esa herramienta en el host. Los demás los descarga este equipo y los envía.

### Repositorios dentro de WSL

En Windows, abre una carpeta mediante `\\wsl.localhost\...` como cualquier carpeta local. Git se ejecuta dentro de esa distribución, con su identidad, firma, claves SSH, gestor de credenciales y hooks. Si va lento, la aplicación propone abrirlo por SSH a WSL.

## Resumen

### Resumen del repositorio

Es la página con la que se abre un repositorio, salvo que elijas otra. Sus tarjetas muestran los colaboradores, un año de actividad de commits, los lenguajes, el árbol de trabajo, los últimos commits, el estado de las ramas (fusionadas, obsoletas, muy atrasadas), la distancia de una rama a su upstream y la actividad reciente.

### Varios repositorios

**Mesa de trabajo**, en Inicio, muestra tus repositorios con sus árboles de trabajo y ramas; allí, **Cronología** reúne sus commits recientes. Ninguna de las dos descarga nada de los remotos.

## Hooks

Un hook es una comprobación que la aplicación ejecuta **antes** de hacer push, un commit o borrar una rama, para detectar un error cuando aún es barato corregirlo. Están en **Configuración → Hooks**.

Los hooks comprueban lo que se hace en esta aplicación. Los push y commits hechos con `git` en la línea de comandos solo se comprueban si instalas los hooks de Git (más abajo). **Ejecutar hooks** apaga todos los hooks a la vez sin borrarlos.

### Cuándo se ejecutan y qué hacen

| Fase | Qué lee |
| --- | --- |
| Antes de un push | Los commits que se van a enviar, sus cambios, la rama y el remoto |
| Antes de un commit | Los cambios en el área de preparación y el mensaje que vas a confirmar |
| Antes de borrar una rama | El nombre de la rama y los commits que ningún remoto tiene |

Cuando un hook encuentra algo, su **gravedad** decide qué ocurre:

- **Avisar**: muestra lo encontrado y deja que la acción continúe.
- **Preguntar antes**: retiene la acción hasta que la confirmes.
- **Bloquear**: detiene la acción hasta que se desactive el hook o desaparezca la causa.

Un hook puede limitarse a ciertas ramas o remotos con globs como `release/*`.

### Añadir un hook

Elige **Añadir hook** y luego una comprobación integrada para esa fase, o **Tus propias reglas** para empezar de cero. Las comprobaciones integradas cubren, entre otras: autores y coautores de un push, commits con otro correo, ramas protegidas (`main`, `master`, `release/*` por defecto), commits sin terminar (`wip`, `fixup!`, `do not push`), formato del mensaje, demasiados commits, un remoto que ha avanzado, secretos y archivos de claves, marcas de conflicto, restos de depuración, archivos prohibidos, archivos y cambios grandes, un HEAD desacoplado y trabajo sin publicar en una rama a punto de borrarse.

Cada preajuste tiene algunos campos, como los patrones de rama o el archivo más grande permitido. Bajo el formulario, un hook es solo una lista de **reglas**, así que un preajuste se puede seguir editando.

### Escribe tus propias reglas

Una regla lee una parte del push o del commit y prueba cada cosa que lee con un único comprobador:

| Comprobador | Úsalo para |
| --- | --- |
| Regex | Buscar un patrón en cualquier parte del texto |
| Glob | Coincidir con rutas o nombres; `*` cruza carpetas, `?` es un carácter |
| Palabras | Buscar palabras sin distinguir mayúsculas |
| Expresión | Comprobar hechos como `total > 20 && !newBranch` o `size > 5 * MB` |
| Comando | Ejecutar tu propio comando de shell en la raíz del repositorio |

Lo que una regla puede leer: asuntos, cuerpos o mensajes completos de los commits, correos del autor y del committer, la rama y la rama remota, tu correo de Git, líneas añadidas, rutas de archivos cambiados o personas. **No** informa de lo que *no* coincide, así que «todos los asuntos deben coincidir» es una regex con **No**. Una regla puede tener su propio mensaje (`{count}` es cuántos coinciden) y su propia gravedad.

Las claves, los tokens y los archivos que no deben confirmarse se buscan en **cada commit** de un push, porque el remoto conserva un commit aunque otro posterior lo deshaga. Tus propias reglas pueden hacer lo mismo si leen `history-lines` o `history-paths`. Cuando los cambios son demasiado grandes para leerlos enteros, el hook lo dice y pregunta en lugar de darlos por buenos.

Una regla de **Comando** se ejecuta en la raíz del repositorio. El código de salida 0 pasa; cualquier otro, o agotar el tiempo, usa la gravedad del hook. Recibe los hechos como variables `LAZYGITGO_*` y como JSON por la entrada estándar (con los commits y sus mensajes, los archivos cambiados y las líneas añadidas), y se detiene a los 30 segundos salvo que fijes otro tiempo (máximo 600).

La pestaña **JSON** muestra el hook entero como texto, para editarlo o pegarlo. Solo se aplica si es válido.

### Ejecutarlos también en Git

Git tiene sus propios hooks, que se ejecutan en cada `git commit` y `git push`, los escriba quien los escriba: tú, un script o un agente. **Hooks de Git**, en la página Hooks, instala ahí los hooks de lazygitGo, en este repositorio, para que esos comandos también se comprueben. No se escribe nada hasta que confirmas, y el diálogo enumera lo que pasa a Git y lo que se queda atrás.

- Un push lo comprueba el `pre-push` de Git, y un commit el `commit-msg`, que ve tanto el mensaje como los cambios preparados.
- Cada hook tiene sus propios botones **Instalar en Git** y **Quitar de Git**, y una etiqueta: **En Git**, **Algunos en Git**, **Puede funcionar en Git** (aún sin instalar) o **Solo en la app**. Git no tiene hook para borrar una rama, así que esos hooks solo funcionan dentro de lazygitGo. El panel solo cuenta los hooks de lazygitGo que están en Git; los demás archivos de hook no se informan.
- Tras escribir los archivos, lazygitGo ejecuta cada uno como lo haría Git. Si un archivo no llega a la app, se quita de nuevo y se te avisa.
- Los commits y pushes hechos dentro de lazygitGo los juzga la propia app, así que Git no pregunta dos veces. Lo que se hace desde la línea de comandos aparece en la pestaña **Hooks** del registro de comandos como *Commit de Git* y *Push de Git*.
- Un hook que solo pregunta necesita a alguien en un terminal que responda; sin nadie, detiene el commit o el push. Define `LAZYGITGO_HOOKS=allow-warnings` para dejar pasar esos hooks.
- No se comprueban los commits hechos durante un rebase, una fusión o un cherry-pick, ni los pushes de etiquetas o borrados. `--no-verify` salta los hooks, como salta cualquier hook de Git, así que protege también las ramas importantes en el servidor.
- lazygitGo nunca sustituye un archivo de hook que escribió otra persona, y no escribe donde apunta `core.hooksPath`. Si lazygitGo se mueve o se elimina, los archivos no hacen nada hasta que lo instales de nuevo. Son solo para repositorios locales, no para espacios de trabajo SSH.

### Probar, compartir y escribir con IA

- **Probar hooks** ejecuta los hooks activados en la rama actual y muestra lo que dirían.
- **Copiar hooks** e **Importar hooks** mueven hooks entre ordenadores como JSON. Los hooks importados se comprueban primero y luego se añaden.
- **Copiar prompt de IA** copia un prompt que enseña a una IA todos los campos, destinos y ejemplos. Añade lo que quieres comprobar y pega el JSON de la IA en **Importar hooks**.
- **Restablecer hooks** vuelve a los hooks integrados y elimina los que añadiste.

Lo que hizo cada hook (pasó, encontró, preguntó, bloqueó) aparece en el registro de comandos, en **Hooks**.

## Configuración

`Ctrl+,` o el botón de la barra de título.

| Página | Contenido |
| --- | --- |
| Apariencia | Tema, color de acento, idioma de la interfaz, fondo de Inicio |
| Tipografía | Fuentes, tamaños, espaciado y radio |
| Comportamiento | Presentación de diffs, fetch en segundo plano, atajos |
| Editor | Integrado o externo, guardado automático |
| LSP | Servidores de lenguaje |
| Espacio de trabajo | Páginas y su orden, botones de la barra de herramientas, posición del terminal y página inicial |
| Caché | Índices de búsqueda y avatares |
| Comandos | Comandos propios |
| Identidades de Git | Nombres y correos por carpeta o servidor |
| Perfiles SSH | Conexiones SSH |
| Hooks | Comprobaciones antes de push, commits y borrado de ramas |
| Actualizaciones | Versión y actualizaciones |

Los **Comandos personalizados** expanden `{{branch}}`, `{{commit}}`, `{{file}}`, `{{root}}` y más, y pueden tener atajos.

Si un repositorio muy grande va lento, ejecuta **Optimizar el rendimiento del repositorio** desde la Paleta de comandos.

**Revisión del repositorio**, en la tarjeta Árbol de trabajo de **Resumen** y en la Paleta de comandos, informa del espacio que ocupa el historial, sus archivos grandes, los commits que no están en ningún remoto, los árboles de trabajo sin carpeta, las ramas cuya rama remota se eliminó y los stashes antiguos. No cambia nada; cada línea lleva a la página que lo resuelve.

### Crea y prueba tu propio efecto de fondo

**Configuración → Apariencia → Efecto de fondo → Personalizar** abre el editor. Pega el código de un efecto, o pulsa **Ver instrucciones para la IA**, añade al final lo que quieres, dáselo a cualquier asistente y pega la respuesta entera. El código se comprueba en cuanto dejas de escribir.

Pruébalo en la vista previa antes de guardarlo:

1. **Los dos temas**: cambia entre **Claro** y **Oscuro**. Los colores que brillan de noche suelen ser demasiado pálidos de día.
2. **El tiempo**: **+10 s** y **+1 min** avanzan para ver qué pasa después. El número de la esquina es el `Time` que ve tu código.
3. **Velocidad y cantidad**: prueba el mínimo y el máximo, porque luego se pueden cambiar en la configuración.
4. **Nitidez**: la línea bajo **Funciona** dice cómo de nítido se verá en tu ventana. La vista previa es más pequeña, así que un efecto pesado se ve allí más nítido.
5. **La ventana entera**: el botón junto a **Oscuro** muestra el efecto a pantalla completa; `Escape` vuelve atrás. Después pulsa **Guardar y usar** y mira el Inicio. El lápiz junto al efecto te devuelve al código.

**Muchas cosas en una imagen**: pon todo lo que nunca se mueve, como el suelo, las casas y los árboles, en `func Still(pos vec2) vec4`. Se dibuja una vez y se conserva, así que puede dar mucho más trabajo. `Effect` dibuja encima solo lo que se mueve. `Still` no puede usar `Time`.

**Dos tipos de código**: un sombreador calcula el color de cada píxel, para luz, nubes y agua. Un dibujo, que empieza con `import "draw"`, pinta formas, figuras e imágenes en Go normal, para paisajes, edificios y personas con una historia. Encima del prompt eliges cuál pedir.

**Empieza por uno grande**: con el editor vacío, pulsa **Comarca medieval**. Recibes entero el efecto de la propia aplicación, en un solo archivo que dibuja exactamente lo mismo, para cambiarlo a tu gusto.

**¿Es seguro?** El código se ejecuta en un entorno aislado: solo puede dibujar y calcular, no leer archivos, usar la red ni iniciar nada. Su tiempo y su memoria tienen un límite en cada imagen, y antes se prueba en un proceso aparte. El que supera un límite se apaga, y la aplicación sigue.

| Mensaje | Qué hacer |
| --- | --- |
| Una línea marcada | Corrige esa línea, o copia las instrucciones para arreglarlo y envíalas al asistente |
| Se ve borroso | Pasa a `Still` lo que no se mueve, o usa **Copiar instrucciones para hacerlo más nítido** |
| La compilación tardó demasiado | Pulsa **Reintentar** si el equipo estaba ocupado; si no, usa menos bucles y listas más cortas |
| Destellos | Haz más lentos los cambios de luz. Los destellos rápidos pueden provocar convulsiones |

## Preguntas frecuentes

**¿Por qué falló una acción?** Haz clic en la línea roja de la barra de estado o abre el registro de comandos con `Ctrl+L`.

**¿Un atajo no responde?** Comprueba que ningún campo de texto tenga el foco, pulsa `?` para ver las teclas del panel y revisa que los atajos estén activados en Configuración.

**¿Falta una página o un botón?** Restáuralo en **Configuración → Espacio de trabajo**; los botones de la barra de estado, también con clic derecho.

**¿La página de Pull Request pide configuración?** No es un error: configura una cuenta de alojamiento de Git.

**¿La aplicación se cerró o muestra un problema inesperado?** Elige **Configuración → Actualizaciones → Exportar diagnóstico** o ejecútalo desde la paleta de comandos. Guarda un archivo de texto con los registros de cierres y los datos de versión. No se envía nada: léelo y adjúntalo a una incidencia.

**¿macOS dice que la app está dañada?** Aún no está notarizada. Muévela a Aplicaciones y elige **Abrir de todos modos** en **Ajustes del Sistema → Privacidad y seguridad**.
