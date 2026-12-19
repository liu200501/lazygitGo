## Lo más destacado

Estas son las funciones que conviene recordar. En los capítulos siguientes encontrarás los detalles.

### La historia de solo unas líneas

En el **Editor**, selecciona unas líneas, haz clic derecho y elige **Historial de estas líneas**. Verás solo los commits que las modificaron y qué cambió en cada uno. Así entenderás el porqué del código más rápido que con un blame de todo el archivo.

### Preparar y descartar por línea

Haz clic en los números de línea del diff para preparar, descartar o copiar solo esas líneas. Así podrás separar dos cambios independientes en dos commits.

### Editar dentro del diff

¿Ves un problema al revisar el diff? Corrígelo ahí mismo y pulsa `Cmd/Ctrl+S`.

### Saber de los conflictos antes de fusionar

El diálogo de fusión muestra qué archivos tendrían conflictos sin modificar el árbol de trabajo.

### Commit en la rama equivocada

Haz clic derecho en la rama actual y elige **Mover commits sin publicar a una rama nueva**.

### Deshacer errores

`z` deshace, `Z` rehace. Con el **Diario de seguridad** activo, descartes, resets y rebases guardan puntos de restauración.

### Una paleta para todo

Pulsa `Cmd/Ctrl+Shift+P` para buscar comandos, ramas, commits, archivos y repositorios.

### Buscar en el código cambiado

**Buscar cambios de código** en el filtro del historial encuentra el commit que añadió o quitó cierto código.

### Parches personalizados

Extrae archivos, bloques o líneas de cualquier commit anterior sin reescribir el historial.

### Avisos sobre secretos y archivos grandes

La aplicación avisa antes de hacer el commit si detecta una clave privada, un token, un archivo `.env` o un archivo de más de 10 MB.

### Varias cosas a la vez

Los **árboles de trabajo** permiten varias ramas a la vez; las **tareas de agente** dan a cada agente el suyo.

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
| Trabajar en un Linux remoto | **Conectar por SSH** en Inicio; después, elige o edita un perfil |
| Ver varios repositorios | **Resumen** en Inicio |
| Desde una terminal | `lazygitGo .` o `lazygitGo "path/to/repository"` |

Activa **Retomar mi espacio de trabajo** en **Configuración → Comportamiento** para volver a la última página de cada repositorio con los mismos filtros, la selección y la posición de desplazamiento.

En macOS, si falta el comando `lazygitGo`, ejecuta **Instalar el comando de terminal lazygitGo** desde la Paleta de comandos.

### Tres entradas que conviene recordar

1. **Paleta de comandos** `Cmd/Ctrl+Shift+P`: casi todas las acciones están aquí.
2. **Menús contextuales** (teclado: `Shift+F10`): archivos, commits y ramas tienen el suyo.
3. **Lista de atajos** `F1`: completa y con búsqueda. `?` muestra solo la página actual.

## La ventana

### Barra de título

Nombre, rama y estado, con botones de paleta, Fetch, Pull, Push, actualizar, editor externo, tema y configuración. Sin remoto, Pull y Push están desactivados; añade uno en la sección de remotos de la página Ramas.

### Barra lateral

Resumen, Editor, Cambios, Historial, Grafo, Ramas, Stash, Etiquetas, Árboles de trabajo, Submódulos, Reflog, Comparar refs y Pull Request.

- Las teclas `1`–`9` y `0` saltan entre ellas.
- Elige las visibles en **Configuración → Espacio de trabajo → Secciones del espacio de trabajo**. Las **tareas de agente** están ocultas por defecto.

### Barra de estado

- A la izquierda, haz clic en el distintivo de la carpeta para copiar la ruta. Las rutas largas se abrevian. Pasa el puntero por encima para verlas completas. Si falla una acción, aparece una línea; haz clic en ella para ver la salida completa.
- A la derecha: uso de recursos y tareas en curso; después terminal, actividad y recuperación, ajustes del alojamiento Git, atajos de teclado, documentación (la brújula) y registro de comandos.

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
| `~` | Repositorios recientes |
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

Si entre lo preparado hay algo que parece una clave o un token, un archivo `.env` o un archivo de más de 10 MB, se te pregunta antes de hacer el commit.

## Historial y grafo

- **Historial**: commits de la rama actual, con archivos y diffs.
- **Grafo**: el grafo de ramas, de la actual o de todas.

Los archivos que abres quedan como pestañas sobre el diff: un clic muestra la vista previa y un doble clic la conserva. **Modo zen**, el botón de arriba a la derecha del diff, lo muestra solo en una ventana grande. Desactiva **Configuración → Comportamiento → Mostrar pestañas sobre los diffs** para tener más espacio.

Filtra por mensaje, autor, rama y ruta. Guarda las combinaciones que uses a menudo en **Filtros guardados**. Con **Buscar cambios de código** puedes buscar directamente en el código añadido o eliminado.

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

### Bisect

Haz clic derecho en un commit que presente el problema e indica una revisión en la que todo funcione. Tras probar cada commit, elige **Bueno** (`g`), **Malo** (`b`) u **Omitir** (`k`). Pulsa `R` para terminar y volver a la revisión inicial.

Para automatizar las pruebas, escribe un comando en **Comando de prueba** y pulsa **Ejecutar pruebas**. El código de salida 0 indica que el commit es bueno, del 1 al 124 que es malo y el 125 que se debe omitir. Cualquier otro código detiene las pruebas. Usa solo comandos de confianza, ya que se ejecutan en la raíz del repositorio al cambiar de revisión.

### Parche personalizado

`Ctrl+B` sobre un commit o un archivo histórico lo añade al parche personalizado. `B` permite revisarlo; después, expórtalo, aplícalo al árbol de trabajo o envíalo a otro. El historial no se reescribe.

### Comparar dos revisiones

Abre **Comparar refs** (o `W`) y elige dos ramas, etiquetas o commits.

### Historia de archivos y líneas

El menú de un archivo ofrece historial y blame. En el editor, selecciona líneas, haz clic derecho y elige **Historial de estas líneas**.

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

Se puede fusionar por defecto, solo fast-forward, con commit de fusión o squash. Antes de confirmar, el diálogo indica si es posible un fast-forward y qué archivos tendrían conflictos (Git 2.38 o superior).

El menú contextual de una rama ofrece otras opciones.

- Si hiciste un commit en la rama equivocada, elige **Mover commits sin publicar a una rama nueva** en la rama actual.
- **Hacer rebase sobre el último commit (con copia de seguridad)** guarda una copia de la rama actual y la actualiza a partir de su rama base.
- **Copia de seguridad** crea una copia de la rama con otro nombre sin cambiar de rama.

En la parte superior de la lista, **Seleccionar varias ramas** permite eliminar varias ramas locales o remotas a la vez. Con **Sincronizar la pila de ramas** puedes revisar y actualizar en conjunto las ramas apiladas. Cuando una rama se queda sin upstream, aparece **Eliminar ramas cuyo upstream ya no existe**.

### Remotos

En el encabezado **Remoto** de la página Ramas, un botón añade un remoto; el menú `⋯` permite hacer fetch, editar, abrir o eliminar cada uno.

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

## Deshacer y recuperar

- **Deshacer / rehacer**. Pulsa `z` para deshacer la última operación de Git que lo permita y `Z` para rehacerla. En jj, usa **Deshacer** y **Rehacer** en el **Registro de operaciones**.
- **Reflog**: consulta estados anteriores; crea una rama, haz checkout o restablece desde ellos.
- **Diario de seguridad**: puntos de restauración de commits, fusiones, descartes, resets y más; todos se pueden deshacer. Desactivado por defecto; actívalo en **Actividad y recuperación** o en Configuración.

No se puede deshacer si el repositorio ha cambiado desde entonces, para no sobrescribir trabajo más reciente.

El **registro de comandos** (`Ctrl+L`) guarda cada comando de Git y su salida. El **Centro de actividad** (`Cmd/Ctrl+Shift+A`) reúne comandos, tareas y avisos de todos los repositorios.

## Pull requests

GitHub, GitLab, Bitbucket y Gitea / Forgejo, incluidos servidores propios.

1. Abre **Configuración del alojamiento de Git** en la barra de estado e indica el servidor, el proyecto y el token. Los tokens se guardan en el llavero del sistema. GitHub y GitLab pueden reutilizar tu sesión de `gh` / `glab`.
2. Abre **Pull Request** en la barra lateral para filtrar solicitudes y leer sus conversaciones, diffs y comprobaciones.
3. `Shift+G` en una rama abre su solicitud en el navegador.

Dentro de la aplicación sirven sobre todo para leer y revisar.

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
- Haz clic derecho en el código para **Dar formato al documento**; `Cmd/Ctrl+Alt+C` copia una referencia de línea.

### Buscar en el proyecto

`Cmd/Ctrl+Shift+F` en el editor, con distinción de mayúsculas y minúsculas, palabra completa, expresiones regulares y carpetas. Los repositorios locales se indexan con Zoekt de forma predeterminada; desactívalo o excluye carpetas en **Configuración → Editor**.

## Terminal y SSH

### Terminal

`` Ctrl+` `` o el botón de la barra de estado. Se acopla abajo, izquierda, derecha o arriba, con pestañas y divisiones; `Ctrl+F` busca. Los shells siguen ejecutándose aunque esté oculta.

### Espacios SSH

Añade un perfil con **Conectar por SSH** en Inicio: ssh-agent, clave privada o contraseña. Git, archivos, búsqueda y terminales se ejecutan en el host remoto. Una clave de host nueva debe confirmarse.

## Tareas de agente

Da a cada agente de programación su propio árbol de trabajo.

1. Muestra las **tareas de agente** en **Configuración → Espacio de trabajo → Secciones del espacio de trabajo**.
2. `n` crea, `r` inicia o reanuda, `o` abre su árbol.
3. Revisa los cambios en la aplicación.

Hay una CLI y RPC locales para automatizar.

## Resumen

### Resumen del repositorio

La primera página de la barra lateral responde a «¿qué hay que hacer?»: elementos pendientes, estado del árbol de trabajo, colaboradores, mapa de calor de commits, cambios de código y salud de las ramas (fusionadas, obsoletas, muy atrasadas).

### Varios repositorios

**Resumen** en Inicio muestra los commits recientes de varios repositorios a la vez. Solo lee; no cambia ni descarga nada.

## Configuración

`Ctrl+,` o el botón de la barra de título.

| Página | Contenido |
| --- | --- |
| Apariencia | Tema, color de acento, idioma de la interfaz, fondo de Inicio |
| Tipografía | Fuentes, tamaños, espaciado y radio |
| Comportamiento | Presentación de diffs, fetch en segundo plano, atajos |
| Editor | Integrado o externo |
| LSP | Servidores de lenguaje |
| Espacio de trabajo | Páginas y su orden, botones de la barra de herramientas, posición del terminal y página inicial |
| Caché | Índices de búsqueda y avatares |
| Comandos | Comandos propios |
| Perfiles SSH | Conexiones SSH |
| Actualizaciones | Versión y actualizaciones |

Los **Comandos personalizados** expanden `{{branch}}`, `{{commit}}`, `{{file}}`, `{{root}}` y más, y pueden tener atajos.

Si un repositorio muy grande va lento, ejecuta **Optimizar el rendimiento del repositorio** desde la Paleta de comandos.

## Preguntas frecuentes

**¿Por qué falló una acción?** Haz clic en la línea roja de la barra de estado o abre el registro de comandos con `Ctrl+L`.

**¿Un atajo no responde?** Comprueba que ningún campo de texto tenga el foco, pulsa `?` para ver las teclas del panel y revisa que los atajos estén activados en Configuración.

**¿Falta una página o un botón?** Restáuralo en **Configuración → Espacio de trabajo**; los botones de la barra de estado, también con clic derecho.

**¿La página de Pull Request pide configuración?** No es un error: configura una cuenta de alojamiento de Git.

**¿macOS dice que la app está dañada?** Aún no está notarizada. Muévela a Aplicaciones y elige **Abrir de todos modos** en **Ajustes del Sistema → Privacidad y seguridad**.
