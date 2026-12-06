# Changelog

Versions follow semantic versioning from v1.0.0: a breaking change means a new major version. The notes
of each version are also published with its GitHub release; this file starts at v1.5.0.

## v1.6.0 (in preparation)

### Output changes

1. **Two types are no longer death volumes.**
   - What changed. `TypesVolumesDeMort` held four type identifiers. Two of them are not death volumes: the light
     probe marker (-588988541, one per map, game object type 29) and the navigation mesh cutter (176825834, type
     28). The table now holds the death volume (937132837) and the soft death volume (-1751270658), both of game
     object type 15, with corrected labels. The two other types have a model: they are kept out of the drawing
     by a separate rule and counted in the new field `BilanCuisson.ObjetsOutilsEditeur`.
   - Bounding to the death volumes (`OptionsCuissonForge.RogneAuxVolumesDeMort`). Without the two types, the box
     of the death volumes can be a local hazard of a few metres. The box is now refused when an anchor lies
     outside it, and the map gets a degradation; a map that asks for the bounding and has no death volume gets
     one too. A box set by hand (`BoiteUtile`) is not checked.
   - Evidence. On the five maps that ask for the bounding, cooked with v1.5.0 and with this version: frame,
     calibration and the three images (render, plan, relief) identical to the pixel. Before, the box was made
     mostly by the cutters and the probe and held the whole map, so it removed nothing. Without the anchor
     check, it would have kept 0 anchors out of 7 on one map and 9 out of 23 on another.
   - Effect on the output. `BilanCuisson.VolumesDeMort` goes down by the probes and cutters of the map
     (1 to 6 on the maps measured); `BilanCuisson.Degradations` gains one entry on a map that asks for the
     bounding and cannot apply it. The drawing does not change.
   - To do on your side. A map whose bounding is refused or impossible gains nothing from the setting and can
     drop it.

2. **Forge objects are drawn at their scale.**
   - What changed. v1.5.0 placed every Forge object at scale 1 and left `Object.Scale` unread. `InstanceForge`
     now applies the stored scale, per local axis (1 when the object has none). The Forge cooking goes further,
     because the game does not apply the scale alone: the `rtgo` drawn in place of an object is recentred on its
     own origin, so its vertices are shifted back to the pivot of the object's own `mode` before scaling; and a
     telescopic object (`ModeForge` 3) scales the reference dimensions of its type, not its model, stays at 1 on
     the axes where all the sizes of its type have the same extent, and stretches around the centre of its box
     where the reference resizes the model. These rules were measured and written by llampwall
     (installation-08), and taken and adapted here.
   - Evidence. Share of the triangles of the navigation mesh that have an object surface within 0.3 unit above or
     below them, on eight Forge maps, at scale 1 (v1.5.0) and with this version: Outlook 41.9 to 87.6 %, Urban
     Raid 53.0 to 93.8 %, Guardian 83.3 to 100 %, Corpo 78.0 to 100 %, Dynasty 93.5 to 99.1 %, Megapolis 77.2 to
     100 %, Isolation 98.8 to 99.9 %, The Pit 28.3 to 99.8 %. The stored scale alone (no pivot, no telescoping)
     worsens four of them.
   - Effect on the output. The **Rendu** and **Relief** backgrounds of every Forge map change (on three maps
     compared, 21 to 51 % of the render pixels and 23 to 54 % of the relief pixels); the **Plan** background, the
     frame and the calibration did not move on them. The objects that were drawn too small or out of place no
     longer scatter strokes over the map; objects that were drawn too small now cover what is under them, roofs
     included. The cooking log counts the telescopic objects and the types whose pivot is assumed (no own
     `mode` with the box of their `rtgo`: their base is put on the position).
   - To do on your side. Settings tuned on the scale-1 drawing (types excluded from the drawing, area of interest)
     should be checked again: the most extended types are not the same.

3. **The relief data gain the stair risers and the walls of covered passages.**
   - What changed. `CalculeTraits` fills two more families of `lines`, written like the others (tenths of a
     pixel of the published frame, first point absolute, then offsets): `treads`, the risers of a staircase
     that the navigation mesh smooths into a ramp, and `under`, the walls of a low floor that the top covers
     (a tunnel, under a bridge). Both read the floors, so they need `CalculeSols` to run before; without floors
     they are empty. `schemaVersion` stays 1; a reader takes a missing key as empty, so the reliefs already
     published stay valid. The idea comes from OpenSpartan Cartographer (Den, MIT licence), which draws
     these lines; its generator is not public, the computation is written here.
   - Evidence. On synthetic meshes: a corridor under a bridge gives its two walls under the bridge only, not
     its mouths; a 0.8 u overhang gives none; a staircase on a mesh ramp gives one riser per step and no step
     line; a smooth ramp and a curb on a flat floor give no riser. On Recharge: 40 risers (40 u) on its
     staircases and 66 walls of covered passages (183 u); the file gains 382 points.
   - Effect on the output. Two keys more in `lines`; nothing else in the data or the image changes.
   - To do on your side. Call `CalculeSols` before `CalculeTraits` (the order `CalculeRelief`, `CalculeSols`,
     `CalculeTraits`), cook the reliefs again to get the new lines, and draw them for the floor shown.

### Added

- `BilanCuisson.ObjetsOutilsEditeur`.
- `TraitsRelief.Contremarches` (`lines.treads`) and `TraitsRelief.Dessous` (`lines.under`);
  `BilanTraits.Contremarches` and `BilanTraits.Dessous`.
- Thresholds: `SeuilContremarche`, `PenteMinContremarche`, `RapportPalier`, `LongueurMinContremarche`,
  `HauteurMinCouvert`, `LargeurMinCouvert`, `LongueurMinDessous`.
- Plan per mode family (see the README): `CalculePlanParMode`, `OptionsPlanParMode`, `PlanParMode` and its
  methods `FamilleDuRadical` and `RetraitDuRadical`, `RetraitFamille` and its method `Garde`, `RegionRetiree`,
  `RaisonRetrait`, `BilanPlanParMode`, `BilanFamilleMode`, `BoitesDesFermants`; constants
  `FamilleAutresModes`, `StatutFamilleDifferente`, `StatutFamilleIdentique`, `StatutFamilleRefusee`,
  `StatutFamilleSansApparition`, `DegradationPlanParModeSansMaillage`, `DegradationPlanParModeSansVariante`,
  `DegradationPlanParModeSansFermantEtiquete`, `PasPlanParMode`, `PartRetraitMax`, `AireRegionRetireeMin`,
  `RayonFermantSansForme`. Nothing existing changes: the common plan, the backgrounds and the relief are the
  same. Evidence: on synthetic meshes, a corridor closed outside Infection, a door and a gate open only in
  Infection, a team blocker that removes nothing, a family without spawn point, a removal over the share
  refused. On native maps, Live Fire removes 38.7 m2 (4.3 %) outside Infection and Streets 55.0 m2 (7.0 %);
  Aquarius, Recharge, Behemoth, Launch Site and Bazaar remove nothing. On eight Forge maps, four differ (1.1
  to 3.2 %) and one is refused (a wing of 38 % behind a door). The principle follows OpenSpartan Cartographer
  (Den, MIT licence); the computation is written here.

## v1.5.0

Requires `github.com/JGtm/halo-infinite-files-reader` v1.3.0. New dependency: `github.com/woozymasta/bcn`
v0.7.0 (MIT, pure Go).

The tag, model, texture and bitmap readers that a program reading other tag groups needs are exported. They come
from the work of llampwall (installation-08), who needed them for a 3D export built on this module. No existing
symbol is removed and no signature changes.

### Output changes

Two fixes change what the renderer produces. Every other change is an addition.

1. **The meshes of a `rtgo` are dequantized between the box of the tag, not between their own bounds.**
   - What changed. v1.4.0 and before stretched each mesh between its `Per Mesh Data` bounds, which are the tight
     box of the mesh. The game quantizes every mesh of a `rtgo` between the first `BoundingBoxBlock` of the tag; a
     mesh smaller than that box was enlarged and shifted towards a corner of its box.
   - Evidence. On seven native maps (6 603 meshes), decoded between the box of the tag 97.6 % of the meshes fall
     back on their own bounds within 1 % of the diagonal, against 51.3 % for the old reading. The world extent of
     the decoded vertices matches the box each instance declares in the structure (which neither reading uses to
     decode): instances more than a quarter of the diagonal off, 4.6 % before and 0.0 % after on Ridgeline's own
     module (`TestGlobauxBienResolus`).
   - Effect on the output. The **Rendu** and **Relief** backgrounds of every native map change, and the Forge
     maps whose objects have a `rtgo` model change less. Ridgeline and Fragmentation, cooked in memory with v1.4.0
     and with v1.5.0 and compared: frame, calibration (origin, scale, size) and clip frame identical; 9.98 % and
     10.89 % of the pixels of the published frame differ; the instances drawn and set aside as scenery move
     (Ridgeline: 5 102 and 859 before, 4 861 and 1 100 after). The **Plan** background and the wall plan do not read
     these meshes and do not change. `BilanCuisson.Dessinees` and `EcarteesDecor` change with the render.
   - Relief figures that moved. On Recharge, the share of the relief taken from the mesh goes from 13.6 % to
     12.8 %, the raw length of the steps from 1 181.8 to 1 096.0 units and the junctions from 920 to 730; on
     Deadlock, the water left after the final clip goes from 17 996 to 18 986 cells (the water removed is the same).
     The expected values of `TestReliefRecharge`, `TestTraitsRecharge` and `TestRecoupeFinaleDeadlock` were updated
     with that justification.
   - API. `RuntimeGeoAsset.Bounds` stays and returns the box of the tag for a `rtgo`, as it already did for a
     `mode` (it returned the bounds of the mesh for a `rtgo`). `RuntimeGeoAsset.BornesRendu` returns the tight
     bounds of a mesh. `RuntimeGeo.BoundsAbs` is now set for a `rtgo` (it was -1). A `rtgo` with no
     `BoundingBoxBlock` is unreadable (none among the 5 521 opened on the seven maps measured).
   - To do on your side. Re-cook the Rendu and Relief backgrounds of the native and Forge maps; a relief computed
     from a cooking of v1.4.0 against a frame cooked with v1.5.0 is stale.
2. **The references of a Forge object definition are read as references.**
   - What changed. A `food` took any 4-byte word equal to the GlobalID of a known tag for a reference. The value 121
     of the property records of four generator types (weapon, grenade and equipment pads) is the GlobalID of a
     114-triangle box of the globals: each of those pads drew that box. A reference now also needs the fourCC of
     its group 12 bytes after the GlobalID (`RefsTypeesDuGroupe`).
   - Evidence. On the 4 235 definitions of the Forge module: 4 116 resolve the same model, 115 none, four types lose
     the box, none changes model.
   - Effect on the output. 82 Forge maps out of 94 lose at most about a hundred boxes of 6 x 4 pixels (2 629
     objects out of 462 949); `BilanCuisson.ObjetsDessines` goes down and `ObjetsSansModele` up by as much. The frame
     does not move unless one of those boxes was alone on the edge of the matter, which is unlikely.

Also, through files-reader v1.3.0: the entries of the `_hd1` companion of a module are read instead of failing
(`ResourceBlob` of a tag with a resource in `_hd1` succeeds). On the maps measured the geometry read is the same, so
no background changes for that reason alone. The fingerprints of `academy_weapon_drills` and `fo05_desert` in
`TestEmpreinteLecteurDeModules` change accordingly (`chasm` does not).

The JSON of `BSPInstances` gains `global_id` and `materials` (omitted when no instance has any; `materials[i]` is the list of `instances[i]`). `Instance` is unchanged and stays comparable.

**Not changed on purpose.** `InstanceForge` still places objects at scale 1. The `.mvar` carries a scale per axis
(`Object.Scale`, files-reader v1.3.0) and applying it alone was measured on six Forge maps against their
navigation mesh: three improve, two worsen, one is unchanged. The game does not apply it alone (it picks the
representation of the object, recentres the model on its origin and treats telescopic objects apart), so it is
left to the caller that reproduces that chain. No option was added for it.

### Added

- Tag reader: `TagInfo` (opaque, read through `Octets`, `TailleEntete`, `NbBlocs`, `NbStructs`, `NbDeps`,
  `NbRefsDonnees`, `PosTableBlocs`, `PosTableStructs`, `BlockAbs`, `BlockAbsSection`, `EstBlocRessource`,
  `SubBlockTarget`, `SousBlocsParOffset`, `RootBlockIndex`, `RootBlockRefs`, `MateriauxInstance`), `MeilleurTagInfo`,
  `TagCandidates`, `LienBloc`, `LiensBlocs`, `CompteChamp`, `RefsInlineDuGroupe`, `RefsTypeesDuGroupe`,
  `DependancesDuGroupe`.
- Models: `RuntimeGeoAsset.Lods`, `ChooseLOD`, `LodEntry`, `LitTriangles`, `LitParts`, `PartMaillage`, `LitUV`,
  `LitUVs`, `NJeuxUV`, `MeshAvecNormales`, `DescripteurTampon`, `Tag`, `Geo`, `VertexDescs`, `IndexDescs`, `Remplace`,
  `OctetsSection`, `HorsPasseVisible`, `BornesRendu`, `BufferDesc`, `NouvelAsset`, `OuvreAsset`,
  `ModeGeoFromTagInfo`, `PremiereBoite`, `ErrSansSections`, `QuatVersRot`; fields `Mesh.Parts`, `Mesh.UV`,
  `Mesh.Normales`, `BSPInstances.Materiaux`, `BSPInstances.GlobalID`, `Noeud.InvAxes`, `Noeud.InvPos`.
- Textures: `LitBitmap`, `LitBitmapImages`, `LitCoucheBitmap`, `LitEnteteBitmap`, `EnteteBitmap`,
  `ProfondeurBitmap`, `Texture`, `GroupeBitmap`, `ErrFormatBitmap`, and the `bitmapdecode` package (`Lookup`,
  `Format`, `Layout`).
- Scenario and Forge: `ParcourtInstances`, `OuvreBSP`, `ModuleIndex.Entree`, `ModeleParType`, `ModeleDuHlmt`,
  `ModeleParHlmtRecursif`, `RefModele`, `RefsVehicule`, `JumeauAny`, `CheminGeometrieForge`,
  `CheminDefinitionsForge`, `GroupeBloc`.

The numbers of the tag format (record sizes, field offsets) are not exported.
