// Fork additions to the upstream inline dictionaries (en/es/ca).
// Kept in a separate patch file so upstream's i18n.svelte.js can be
// taken verbatim on every future merge; deep-merged into messages at
// load time (see i18n.svelte.js). ru overrides live in ru.js and are
// merged on top of en, so ru inherits these too.
export const forkAdditions = {
  en: {
    vmCreate: {
      installMode: 'OS install from ISO',
      installModeHelper:
        'Boots from cdrom first. After the first shutdown the ISO is ejected and boot order goes back to disk automatically.',
      accel3dLabel: '3D acceleration (virgl)',
      accel3dHelper:
        'Virtio-GPU renders on the host GPU. Required by Wayland compositors (niri, sway, Hyprland) and for GL/Mesa apps inside the guest.',
      accel3dUnavailable:
        'This host cannot provide 3D acceleration: it needs a /dev/dri/renderD* node plus QEMU GL modules and libvirt egl-headless support.',
    },
    vms: {
      cloneFromSnapshot: 'Clone from snapshot',
      cloneFromSnapshotRunningHint: 'VM must be shut off to clone from a snapshot',
      cloneFromSnapshotDesc:
        'Create a new VM with the state of "{snap}" from "{vm}". The current VM is left untouched.',
      cloneFromSnapshotStart: 'Start the new VM after cloning',
      cloneFromSnapshotKeepMAC: 'Keep MAC addresses (full clone)',
      cloneFromSnapshotKeepMACHint:
        'The original and the clone must never run at the same time with identical MACs.',
      quickSnapshotDesc: 'Quick snapshot from VM list',
      snapRevertConfirmDesc:
        'Revert the VM to "{name}"? Current state will be lost. A running VM is stopped during the revert.',
      snapRevertConfirmTitle: 'Revert to snapshot?',
    },
    vmDetail: {
      deleteSnapshotDesc:
        'The snapshot will be deleted. Snapshots created after it are kept. Cannot be undone.',
      keepMAC: 'Keep MAC addresses (full clone)',
      keepMACHint:
        'The original and the clone must never run at the same time with identical MACs.',
      currentIso: 'Current: {name}',
      isoEjected: 'ISO ejected',
      noIsoAttached: 'No ISO attached',
      bootDiskOption: 'Disk ({dev})',
      bootBadge: 'Boot',
      isoSearchPlaceholder: 'Search ISO…',
      isoSortLabel: 'Sort',
      isoSortNameAsc: 'Name A–Z',
      isoSortNameDesc: 'Name Z–A',
      isoSortDateDesc: 'Newest first',
      isoSortDateAsc: 'Oldest first',
      isoNoMatch: 'No ISO matches the search',
      xmlTab: 'XML',
      xmlEdit: 'Edit XML',
      xmlSave: 'Save XML',
      xmlCancel: 'Cancel',
      xmlRefresh: 'Refresh',
      xmlCopy: 'Copy',
      xmlSaved: 'Domain redefined from the edited XML.',
      xmlEditHint:
        'Save redefines the VM from this XML; libvirt errors are shown verbatim. Metadata, ownership and disks are untouched.',
    },
    storage: {
      addIsoCatalog: 'Add ISO catalog',
      addIsoCatalogHint: 'Files stay in this folder: webkvm does not copy or delete them.',
      externalPool: 'External catalog',
      externalPoolTip:
        'Files in this folder belong to you: webkvm does not copy them, and deleting the pool leaves them on disk.',
      deleteExternalKeepFiles: 'The folder and its files will remain on disk.',
      isoExternal: 'External directory',
      isoExternalBadge: 'External',
    },
    settings: {
      field_storage_iso_dirs: 'External ISO directories',
      rawTab: 'Raw config',
      rawHint:
        'The whole configuration file as JSON. Secrets are masked; submitting the mask leaves the stored secret untouched. Unknown keys are kept. Validation is all-or-nothing: nothing is saved while any value is rejected.',
      rawSave: 'Save',
      rawReload: 'Reload',
      rawSaved: 'Raw configuration saved.',
      rawLoadFailed: 'Could not load the raw configuration: {error}',
      rawRejected: 'The configuration was rejected — nothing was saved.',
      rawMustBeObject: 'The raw configuration must be a JSON object.',
      rawProblemsTitle: 'Configuration problems',
      problemsTitle: 'Configuration problems',
      problemsCorruptNote:
        'The original file was kept next to config.json (config.json.corrupt-…). Fix it, delete it, or edit the values above.',
    },
    errors: {
      networkUnreachable: "Can't reach the server. Check your connection and try again.",
    },
    multiview: {
      moreActions: 'Snapshot / ISO actions',
      noCdromHint: 'Add a CDROM in the VM settings to attach an ISO.',
      revertRunningWarn:
        'The VM is running: the console will disconnect and the VM will be shut off before the revert.',
    },
    networks: {
      reservationAdded: 'Reservation for "{mac}" added.',
      reservationDeleted: 'Reservation "{mac}" removed.',
      reservationDeleteDesc:
        '"{ip}" will no longer be pinned to this MAC. Existing leases on the bridge are not released.',
      reservationDeleteTitle: 'Remove reservation "{mac}"?',
      reservationRequired: 'MAC and IP are required.',
    },
    workstation: {
      confirmShutdownDesc: 'A graceful ACPI shutdown will be sent to the machine.',
      confirmShutdownTitle: 'Shut down "{name}"?',
      libraryEmpty: 'No machines match the filter',
      noSelection: 'Select a machine',
      noSelectionDesc: 'Pick a machine from the library to see its live console here.',
      restart: 'Restart',
      subtitle:
        'Immutable traceability of security events, logins, hardware changes and virtual machine operations.',
      title: 'Host Operating System Updates',
      vncBadge: 'VNC',
    },
  },
  es: {
    vmCreate: {
      installMode: 'Instalar SO desde ISO',
      installModeHelper:
        'Arranca primero desde el cdrom. Tras el primer apagado, la ISO se expulsa y el arranque vuelve al disco automáticamente.',
      accel3dLabel: 'Aceleración 3D (virgl)',
      accel3dHelper:
        'Virtio-GPU renderiza en la GPU del anfitrión. Necesario para compositores Wayland (niri, sway, Hyprland) y para apps con GL/Mesa dentro del invitado.',
      accel3dUnavailable:
        'Este anfitrión no puede ofrecer aceleración 3D: requiere un nodo /dev/dri/renderD* y módulos GL de QEMU con soporte egl-headless en libvirt.',
    },
    vms: {
      cloneFromSnapshot: 'Clonar desde instantánea',
      cloneFromSnapshotRunningHint: 'La VM debe estar apagada para clonar desde una instantánea',
      cloneFromSnapshotDesc:
        'Crea una nueva VM con el estado de "{snap}" de "{vm}". La VM actual no se modifica.',
      cloneFromSnapshotStart: 'Iniciar la nueva VM tras clonar',
      cloneFromSnapshotKeepMAC: 'Conservar direcciones MAC (clon completo)',
      cloneFromSnapshotKeepMACHint:
        'El original y el clon no deben ejecutarse nunca a la vez con las mismas MAC.',
      quickSnapshotDesc: 'Instantánea rápida desde la lista de VMs',
      snapRevertConfirmDesc:
        '¿Revertir la VM a "{name}"? Se perderá el estado actual. Una VM en marcha se detiene durante la reversión.',
      snapRevertConfirmTitle: '¿Revertir a la instantánea?',
    },
    vmDetail: {
      deleteSnapshotDesc:
        'La instantánea se borrará. Las instantáneas creadas después se conservan. No se puede deshacer.',
      keepMAC: 'Conservar direcciones MAC (clon completo)',
      keepMACHint: 'El original y el clon no deben ejecutarse nunca a la vez con las mismas MAC.',
      currentIso: 'Actual: {name}',
      isoEjected: 'ISO expulsada',
      noIsoAttached: 'Sin ISO conectada',
      bootDiskOption: 'Disco ({dev})',
      bootBadge: 'Arranque',
      isoSearchPlaceholder: 'Buscar ISO…',
      isoSortLabel: 'Ordenar',
      isoSortNameAsc: 'Nombre A–Z',
      isoSortNameDesc: 'Nombre Z–A',
      isoSortDateDesc: 'Primero las más nuevas',
      isoSortDateAsc: 'Primero las más viejas',
      isoNoMatch: 'Ninguna ISO coincide con la búsqueda',
      xmlTab: 'XML',
      xmlEdit: 'Editar XML',
      xmlSave: 'Guardar XML',
      xmlCancel: 'Cancelar',
      xmlRefresh: 'Actualizar',
      xmlCopy: 'Copiar',
      xmlSaved: 'Dominio redefinido desde el XML editado.',
      xmlEditHint:
        'Guardar redefine la VM desde este XML; los errores de libvirt se muestran tal cual. Metadatos, propiedad y discos no se tocan.',
    },
    storage: {
      addIsoCatalog: 'Añadir catálogo ISO',
      addIsoCatalogHint:
        'Los archivos permanecen en la carpeta: webkvm no los copia ni los elimina.',
      externalPool: 'Catálogo externo',
      externalPoolTip:
        'Los archivos de esta carpeta son suyos: webkvm no los copia y al eliminar el grupo no los borra.',
      deleteExternalKeepFiles: 'La carpeta y sus archivos permanecerán en el disco.',
      isoExternal: 'Directorio externo',
      isoExternalBadge: 'Externa',
    },
    settings: {
      field_storage_iso_dirs: 'Directorios externos de ISO',
      rawTab: 'Configuración en bruto',
      rawHint:
        'El archivo de configuración completo como JSON. Los secretos van enmascarados; enviar la máscara deja el secreto guardado intacto. Las claves desconocidas se conservan. La validación es todo-o-nada: no se guarda nada mientras algún valor sea rechazado.',
      rawSave: 'Guardar',
      rawReload: 'Recargar',
      rawSaved: 'Configuración en bruto guardada.',
      rawLoadFailed: 'No se pudo cargar la configuración en bruto: {error}',
      rawRejected: 'La configuración fue rechazada — no se guardó nada.',
      rawMustBeObject: 'La configuración en bruto debe ser un objeto JSON.',
      rawProblemsTitle: 'Problemas de configuración',
      problemsTitle: 'Problemas de configuración',
      problemsCorruptNote:
        'El archivo original se conservó junto a config.json (config.json.corrupt-…). Arréglalo, elimínalo o edita los valores de arriba.',
    },
    errors: {
      networkUnreachable:
        'No se puede conectar con el servidor. Comprueba la conexión e inténtalo de nuevo.',
    },
    multiview: {
      moreActions: 'Acciones de instantánea / ISO',
      noCdromHint: 'Añade un CDROM en la configuración de la VM para conectar una ISO.',
      revertRunningWarn:
        'La VM está en ejecución: la consola se desconectará y la VM se apagará antes de revertir.',
    },
    networks: {
      reservationAdded: 'Reserva para "{mac}" añadida.',
      reservationDeleted: 'Reserva "{mac}" eliminada.',
      reservationDeleteDesc:
        '"{ip}" ya no quedará fijada a esta MAC. Los leases existentes del puente no se liberan.',
      reservationDeleteTitle: '¿Eliminar la reserva "{mac}"?',
      reservationRequired: 'MAC e IP son obligatorios.',
    },
    workstation: {
      confirmShutdownDesc: 'Se enviará un apagado ACPI correcto a la máquina.',
      confirmShutdownTitle: '¿Apagar "{name}"?',
      libraryEmpty: 'Ninguna máquina coincide con el filtro',
      noSelection: 'Selecciona una máquina',
      noSelectionDesc: 'Elige una máquina de la biblioteca para ver su consola en vivo aquí.',
      restart: 'Reiniciar',
      subtitle:
        'Trazabilidad inmutable de eventos de seguridad, inicios de sesión, cambios de hardware y operaciones de máquinas virtuales.',
      title: 'Actualizaciones del sistema operativo anfitrión',
      vncBadge: 'VNC',
    },
  },
  ca: {
    vmCreate: {
      installMode: 'Instal·la el SO des de la ISO',
      installModeHelper:
        "Arrenca primer des del cdrom. Després del primer apagament, la ISO s'expulsa i l'arrencada torna al disc automàticament.",
      accel3dLabel: 'Acceleració 3D (virgl)',
      accel3dHelper:
        "Virtio-GPU renderitza a la GPU de l'amfitrió. Necessari per a compositors Wayland (niri, sway, Hyprland) i per a apps amb GL/Mesa dins del convidat.",
      accel3dUnavailable:
        'Aquest amfitrió no pot oferir acceleració 3D: cal un node /dev/dri/renderD* i mòduls GL de QEMU amb suport egl-headless a libvirt.',
    },
    vms: {
      cloneFromSnapshot: "Clona des d'una instantània",
      cloneFromSnapshotRunningHint: "La VM ha d'estar apagada per clonar des d'una instantània",
      cloneFromSnapshotDesc:
        'Crea una VM nova amb l\'estat de "{snap}" de "{vm}". La VM actual no es modifica.',
      cloneFromSnapshotStart: 'Arrenca la VM nova després de clonar',
      cloneFromSnapshotKeepMAC: 'Conservar adreces MAC (clon complet)',
      cloneFromSnapshotKeepMACHint:
        "L'original i el clon mai s'han d'executar alhora amb les mateixes MAC.",
      quickSnapshotDesc: 'Instantània ràpida des de la llista de VMs',
      snapRevertConfirmDesc:
        'Revertir la VM a "{name}"? Es perdrà l\'estat actual. Una VM en marxa s\'atura durant la reversió.',
      snapRevertConfirmTitle: '¿Revertir a la instantània?',
    },
    vmDetail: {
      deleteSnapshotDesc:
        "La instantània s'esborrarà. Les instantànies creades després es conserven. No es pot desfer.",
      keepMAC: 'Conservar adreces MAC (clon complet)',
      keepMACHint: "L'original i el clon mai s'han d'executar alhora amb les mateixes MAC.",
      currentIso: 'Actual: {name}',
      isoEjected: 'ISO expulsada',
      noIsoAttached: 'Sense ISO connectada',
      bootDiskOption: 'Disc ({dev})',
      bootBadge: 'Arrencada',
      isoSearchPlaceholder: 'Cerca ISO…',
      isoSortLabel: 'Ordena',
      isoSortNameAsc: 'Nom A–Z',
      isoSortNameDesc: 'Nom Z–A',
      isoSortDateDesc: 'Primer les més noves',
      isoSortDateAsc: 'Primer les més velles',
      isoNoMatch: 'Cap ISO coincideix amb la cerca',
      xmlTab: 'XML',
      xmlEdit: 'Edita el XML',
      xmlSave: 'Desa el XML',
      xmlCancel: 'Cancel·la',
      xmlRefresh: 'Actualitza',
      xmlCopy: 'Copia',
      xmlSaved: 'Domini redefinit des del XML editat.',
      xmlEditHint:
        "Desar redefineix la MV des d'aquest XML; els errors de libvirt es mostren tal qual. Metadades, propietat i discs no es toquen.",
    },
    storage: {
      addIsoCatalog: 'Afegeix catàleg ISO',
      addIsoCatalogHint: 'Els fitxers queden a la carpeta: webkvm no els copia ni els esborra.',
      externalPool: 'Catàleg extern',
      externalPoolTip:
        'Els fitxers d’aquesta carpeta són seus: webkvm no els copia i en suprimir el grup no els esborra.',
      deleteExternalKeepFiles: 'La carpeta i els seus fitxers romandran al disc.',
      isoExternal: 'Directori extern',
      isoExternalBadge: 'Externa',
    },
    settings: {
      field_storage_iso_dirs: 'Directoris externs d’ISO',
      rawTab: 'Configuració en brut',
      rawHint:
        'El fitxer de configuració complet com a JSON. Els secrets van emmascarats; enviar la màscara deixa el secret desat intacte. Les claus desconegudes es conserven. La validació és tot-o-res: no es desa res mentre algun valor sigui rebutjat.',
      rawSave: 'Desa',
      rawReload: 'Recarrega',
      rawSaved: 'Configuració en brut desada.',
      rawLoadFailed: 'No s’ha pogut carregar la configuració en brut: {error}',
      rawRejected: 'La configuració ha estat rebutjada — no s’ha desat res.',
      rawMustBeObject: 'La configuració en brut ha de ser un objecte JSON.',
      rawProblemsTitle: 'Problemes de configuració',
      problemsTitle: 'Problemes de configuració',
      problemsCorruptNote:
        'El fitxer original es va conservar al costat de config.json (config.json.corrupt-…). Arregla’l, elimina’l o edita els valors de dalt.',
    },
    errors: {
      networkUnreachable:
        'No es pot connectar amb el servidor. Comprova la connexió i torna-ho a provar.',
    },
    multiview: {
      moreActions: "Accions d'instantània / ISO",
      noCdromHint: 'Afegeix un CDROM a la configuració de la MV per connectar una ISO.',
      revertRunningWarn:
        "La MV està en execució: la consola es desconnectarà i la MV s'aturarà abans de revertir.",
    },
    networks: {
      reservationAdded: 'Reserva per a "{mac}" afegida.',
      reservationDeleted: 'Reserva "{mac}" eliminada.',
      reservationDeleteDesc:
        '"{ip}" ja no quedarà fixada a aquesta MAC. Els leases existents del pont no s\'alliberen.',
      reservationDeleteTitle: 'Eliminar la reserva "{mac}"?',
      reservationRequired: 'MAC i IP són obligatoris.',
    },
    workstation: {
      confirmShutdownDesc: "S'enviarà un apagat ACPI correcte a la màquina.",
      confirmShutdownTitle: 'Aturar "{name}"?',
      libraryEmpty: 'Cap màquina coincideix amb el filtre',
      noSelection: 'Tria una màquina',
      noSelectionDesc:
        'Selecciona una màquina de la biblioteca per veure la seva consola en directe aquí.',
      restart: 'Reinicia',
      subtitle:
        "Traçabilitat immutable d'esdeveniments de seguretat, inicis de sessió, canvis de maquinari i operacions de màquines virtuals.",
      title: 'Actualitzacions del sistema operatiu amfitrió',
      vncBadge: 'VNC',
    },
  },
};
