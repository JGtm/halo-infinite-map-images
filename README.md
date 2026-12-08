# github.com/JGtm/halo-infinite-map-images

Map-image generator for Halo Infinite: renders the top-down background image of a map from the
geometry stored in the game's own `.module` archives.

## Status

Used in production by LevelUp since October 2026. From v1.0.0 the exported API follows semantic
versioning (a breaking change means a new major version). Published as a Go module in its own
repository; versions are tagged `vX.Y.Z`.

## What it is

Two packages, built on `github.com/JGtm/halo-infinite-files-reader`: `himap` (the map and tag readers and the renderer) and `bitmapdecode` (one mip level of a `bitm` texture to an 8-bit image). `himap`:

- `CuitCarteNative` renders a native map from its `.module` (placed instances, runtime
  geometry, z-buffer and normals seen from above, water, death-volume boundary) and returns the
  `Rendu` plus a `BilanCuisson` that counts what was drawn and lists every degradation.
- `CuitCarteForge` does the same for a Forge map (canvas plus the objects of its `.mvar`,
  clipped to the navigation mesh).
- `FondPNG` encodes a `Rendu` as an image in one of the `StyleFond` looks; `CalageDuRendu` gives
  the pixel -> world mapping to publish with it.
- `NewModuleIndex`, `ReadModuleInstances`, `ReadModuleBSPBounds` and `ReadRuntimeGeoTag` are the
  lower-level readers the renderer is made of, exported for diagnostics.
- `DeployRoot` finds a local installation (`LEVELUP_HALO_DEPLOY`, else the usual locations).
- `CandidatsInstallation` lists the `deploy` folders the game may be in for a store
  (`himap.BoutiqueSteam`: the Steam folder from the Windows registry plus every library of
  `libraryfolders.vdf`; `himap.BoutiqueXbox`: `XboxGames` on each fixed drive). It validates
  nothing and reads no environment variable; a read error comes back next to the candidates
  found. Empty outside Windows.
- `ValideDeploy` checks that a folder is a `deploy` root (`<folder>/<pc|ds|any>/levels/multi`
  exists for at least one variant); the error wraps `ErrDeployInvalide` and says what is missing.
- `TagInfo`, `RuntimeGeoAsset` and `LitBitmap` and the readers around them read the tags of the game directly; see
  "Reading game files" below.

## What it is not

- No map catalogue: the objective positions that frame and calibrate a map (`Ancres`), the
  per-map tuning and the choice of style are yours; this module does not know which map is which.
- No asset pipeline: it returns an image and a `BilanCuisson`; naming, sidecar files, caching
  and publication belong to the caller.
- No game data: it needs your own Halo Infinite installation and ships none of its files.
- Not a replay or analytics layer: it draws geometry, it does not read matches or films.

## Install

```
go get github.com/JGtm/halo-infinite-map-images@v1.5.0
go get github.com/JGtm/halo-infinite-files-reader@v1.3.0
```

Works from any Go module; no `replace` directive is needed. `himap` imports `github.com/JGtm/halo-infinite-files-reader`, so install both.

## Example

From `himap/example_test.go`, compiled by `go vet` (it does not run without the game):

```go
deploy := "/path/to/Halo Infinite/deploy" // your install's deploy folder, or let himap.DeployRoot discover it
r, bilan, err := himap.CuitCarteNative(context.Background(), himap.OptionsCuisson{
	RacineDeploy: deploy,
	CheminModule: deploy + "/pc/levels/multi/ridgeline/ridgeline-rtx-new.module",
	Ancres:       [][3]float64{{12.5, -40.0, 3.0}, {-60.2, 18.7, 2.5}}, // objectives, world metres
})
if err != nil {
	log.Fatal(err)
}
log.Printf("%d instances drawn, %d degradations", bilan.Dessinees, len(bilan.Degradations))

img := himap.FondPNG(r, r.NX, r.NY, nil, himap.StyleFondParDefaut)
out, err := os.Create("ridgeline.png")
if err != nil {
	log.Fatal(err)
}
defer out.Close()
if err := png.Encode(out, img); err != nil {
	log.Fatal(err)
}
x0, y0, mpp := himap.CalageDuRendu(r) // pixel -> world: x = x0 + (px+0.5)*mpp, y = y0 - (py+0.5)*mpp
log.Printf("origin (%.1f, %.1f), %.4f m/px", x0, y0, mpp)
```

The anchors above are placeholders; real ones come from your own map data.

To offer the installations of the machine (`ExampleCandidatsInstallation` in the same file):

```go
for _, boutique := range []himap.Boutique{himap.BoutiqueSteam, himap.BoutiqueXbox} {
	candidats, err := himap.CandidatsInstallation(boutique)
	if err != nil {
		log.Printf("%s: partial search: %v", boutique, err)
	}
	for _, c := range candidats {
		if err := himap.ValideDeploy(c); err != nil {
			continue // not installed here, or not a deploy folder
		}
		log.Printf("%s: Halo Infinite found in %s", boutique, c)
	}
}
```

## Native maps and the navigation mesh

Every native map except `sgh_interlock` and `academy_tutorial` carries the navigation mesh agents
walk on, baked into a resource of its `any` module (the `pc` module holds the render geometry).
`ChargeMaillageNatif(ctx, deploy, "ctf_bazaar")` returns it as a `*hinavmesh.Maillage` plus a
`BilanMaillage` (which resource was decoded, how many secondary meshes were ignored, how many
candidates could not be read); `ErrSansMaillage` means the map has none, and the cooking then
runs without one. Check `BilanMaillage.Illisibles`: when it is not zero the decoded mesh is the
largest *readable* candidate, which may be a secondary one if the real main resource could not
be extracted (a warning is logged).

`sgh_interlock` (Live Fire) keeps its geometry in the shared module `pc/globals/common-rtx-new.module`,
and its mesh in the matching `any/globals/common-rtx-new.module`, next to the meshes of neighbouring
arenas. `ChargeMaillageNatifGeometriePartagee(ctx, deploy, "sgh_interlock", geometryModule, anchors)` tries the
map's own `any` module first (a map that carries a mesh gets exactly what `ChargeMaillageNatif` returns),
then, when `geometryModule` lies under `pc/globals/`, picks in the shared module the mesh of the arena
`ChoisitBSP` retains for the geometry: at least half of its vertices inside the arena box, then the most
objective anchors inside its footprint, then the largest share of vertices in the arena, then the smallest
footprint. The other readable meshes count in `BilanMaillage.Secondaires`; `ErrSansMaillage` means none
falls in the arena.

Both cooking chains take the mesh through one `OptionsNavmesh` (`OptionsCuisson.Navmesh` for
native maps, `OptionsCuissonForge.Navmesh` for Forge maps, whose mesh comes from the variant's
`navmesh.blob` via `hinavmesh.Decode`): the mesh replaces the anchor interpolation as the
reference surface, `Rogne` erases the matter farther than `Marge` metres (zero means 0.5 m, on both
chains) from it in the shape given by `Mode`, `Tolerance` empties cells whose surface is farther than that from the mesh floor, and
`NiveauHaut` keeps the highest level where two overlap. On native maps the clipping runs after
the other erasing steps, so `BilanCuisson.CellulesHorsNavmesh` counts the matter of the final
image that the mesh removed.

`PlanDesMurs(maillage, garde)` returns the floor plan as world-metre segments: the mesh edges that
only one kept face carries (`garde` says, per face, which ones count; nil keeps them all), in a
stable order (an error for an out-of-range vertex index). `PlanRogneAuCadre(plan, calage)` cuts the
segments at the frame of a background image. `StylePlan` renders a `Rendu` as a flat fill outlined
at its silhouette, to judge a clipping; it is a diagnostic look, not the default one.

### Components kept

A navigation mesh can hold slabs that are not the arena: on fifteen Forge maps the largest
component is the canvas floor, not the playable ground. `ComposantesRetenues(maillage, ancres,
matiere)` decides which connected components to keep (two faces are connected as soon as they
share a vertex). A component is kept when:

- it carries at least one objective anchor with a vertical support: the anchor's XY falls inside
  one of its faces and its altitude is within 2 m of that face (`AppuiVerticalAncre`); or
- it covers at least 4 m2 (`AireMinimaleIlot`) and at least 90 % of its area lies on the matter of
  the render when the clipping happens (`PartMinimaleSurMatiere`): a playable islet without any
  objective, such as an isolated weapon pedestal, stays.

If nothing passes (no anchor, no matter), the component with the largest area is kept. The result
(`Retenues`) gives the per-face mask and counts: kept and discarded components, their areas, how
many were kept by anchor and by matter. `BilanCuisson.Navmesh` carries the same counts.

Both cooking chains apply the selection twice. The reference surface is armed before the
geometry is projected, so it only knows the anchors (and the fallback) and reads only the faces of
the kept components; the clipping runs after the projection and chooses again with the render's
matter, which can save islets the reference ignored (they are drawn but have no reference: neither the
substitution nor the tolerance filter touches them). This second selection runs even without
`Rogne`, because it sets the mesh coverage that `CombleAuMaillage` fills.

### Silhouette mode

`OptionsNavmesh.Mode` shapes the clipping mask. `ModeFaces` (the default) keeps the matter within
`Marge` of the kept faces. `ModeSilhouette` also keeps every hole that cannot be reached from the
border of the grid by walking outside the mask: rocks, pillars and water inside the arena stay
drawn, while a gap open to the outside (a canyon, a bay) stays out. `BilanCuisson.Navmesh` records
the mode and margin that were applied.

The default margin is now 0.5 m on both chains (it was 3 m on both): a 3 m margin kept
the rocks and cliffs that border an arena without being part of it. Pass `Marge: 3` for the old
behaviour. `OptionsCuissonForge.CombleAuMaillage` fills with the same resolved margin (`Navmesh.Marge`, or the default).

### Plan image

`PlanPNG(maillage, garde, calage)` draws the height plan of the kept faces. Each face is rasterised
at its altitude (the mean of its vertices) and the top wins per pixel, as seen from the sky. The tint
follows the altitude on a continuous six-step ramp, cold and dark at the bottom, warm and light at the
top (`#60708C #7E8C96 #9EA6A0 #BEBEA0 #DCD6A4 #F6ECB0`), spread between the 2nd and 98th percentiles of
the kept faces' altitudes; a map flatter than 1 m is drawn at the middle of the ramp. The ramp was
checked by Machado 2009 simulation (protanopia, deuteranopia, tritanopia): OKLab lightness is monotone,
and neighbouring steps stay at least 6.7 (x100) apart in each. Do not change it without redoing that
measurement.

A pixel is darkened (a drop shadow) when the pixel 0.7 m to the north-west (at least 2 px) has a top
more than 1.2 m above its own: a step reads as a step. Border edges (seen by one kept face) are drawn
in dark ink, 7 cm thick (at least 1 px); where a level more than 1.5 m higher covers an edge it is
drawn as a grey dashed line instead (6 px drawn, 6 px skipped), a hidden edge. Holes of the mesh
(rocks, pillars) have no face and stay transparent, with their edges drawn.

Output change in v1.3.1: what no kept face covers (the void outside the mesh and its holes) is now
transparent (alpha 0, colour 0) where v1.3.0 painted an opaque light paper (`#F0F1EC`). Faces, shadows
and edges are unchanged pixel for pixel and stay opaque; edges overwrite their pixel and never blend,
so no partial alpha appears. The image is meant to be shown as is, in place of the textured background.

`CalageFondDuRendu(r)` gives the frame of a `Rendu`, so the image has the dimensions and the
calibration of the background, so that the two overlay exactly. Faces and edges are cut at the frame
(`PlanRogneAuCadre` does the same for the wall plan).

### Final clip

When `OptionsNavmesh.Rogne` is armed, the clipping mask (kept components, resolved margin, holes
filled in silhouette mode) is kept and applied a last time at the very end of both chains, after the
water and every layer painted since: matter, assumed ground and water outside the plan silhouette are
removed. Water is posed after the mesh clipping and does not know its mask; without this step it
overflowed the plan view (Deadlock). No selection is redone. `BilanNavmesh.CellulesFinales` and
`EauRetiree` count what the final step removed, and `BilanCuisson.CellulesEau` is lowered by the
water removed.

The plan is the reference mask: when the mesh clipping is armed, the named-zones clipping
(`RogneAuxZones`) never erases a cell inside the plan silhouette. Its effective mask is the union of
the dilated zones and the silhouette; without mesh clipping nothing changes. On the Forge chain the
silhouette is the very mask of the final clip. On the native chain the zones run before the mesh
clipping, so the silhouette is computed just before them from the matter of that moment; the mesh
clipping then chooses the components for good and the final clip uses that definitive mask, which
can differ slightly.
`BilanCuisson.CellulesSauveesParPlan` counts the cells of matter outside the zones that the
silhouette kept (on Catalyst, the south platform that no callout covers).

Breaking change from v1.0.x: `OptionsCuissonForge` lost `NavmeshReference`, `RogneAuNavmesh`,
`MargeNavmeshCarte`, `ToleranceNavmesh` and `MaillageNiveauHaut`, replaced by `Navmesh`.
`ArmeReferenceDepuisNavmesh` takes the face mask and the high-level flag as parameters and the package
variable `NiveauHautNavmesh` is gone. `PlanDesMurs` returns `(PlanMurs, error)` and takes the face mask.
The default clipping margin went from 3 m to 0.5 m on both chains, and the component selection is now
applied (the reference reads only the kept components).

### Relief

`CalculeRelief(ctx, rendu, maillage, garde, calage)` computes the relief of a cooked `Rendu` in the
frame (`CalageFond`) of the background that is *published*, not the one of the cooking: a re-cooking can
come out smaller, larger or shifted, and the published frame is the reference. It returns a `*Relief`:

- `Image`, one pixel per pixel of the frame: `q = R + 256 G` is the height of the top, in steps of 1/256
  game unit from `Donnees.Height.Z0` (the integer part, rounded down, of the lowest height); `B` holds two
  flags (`DrapeauSurCarte`: the height is known and the pixel is in the kept zone; `DrapeauSolMaillage`:
  the height comes from the navigation mesh, not from the geometry); `A` is 255 where the height is known
  and 0 elsewhere (then `R`, `G` and `B` are 0), never anything in between, so that a 2D canvas, which
  stores premultiplied pixels, gives back exactly what was written;
- `Zone`, the kept zone as a mask: the kept faces of the mesh widened by `MargeNavmesh`, narrow passages
  closed, enclosed hollows filled, specks (under `AireMinAnneau`) dropped; without a mesh, the extent of
  the matter;
- `Donnees`, the content of the `.relief.json.gz` file (gzip-compressed; never a bare `.json`, which a replay background index would take for a sidecar) (`DonneesRelief`): the frame the image was projected to
  (a consumer compares it to the frame of the published background: if they differ the relief is stale),
  the height range, the share of the zone whose height comes from the mesh, the degradations as codes;
- `Bilan`, what the computation measured (counts, share, frame offset, matter lost outside the frame).

The top of a pixel is the height of the cooked `Rendu` at the centre of the published pixel (nearest
neighbour, never an average, which would invent a slope on both sides of a wall), completed by the highest
mesh floor where the cooking has no matter at all (natural terrain filled flat in the background) or where
that floor lies more than `ToleranceDessusSol` above the render: the top is never under a walkable floor.
A scale different from the published frame's is refused (`ErrEchelleDifferente`: re-cook the background);
a shifted or larger frame is not an error, its pixels outside the cooked grid have no height from the
render and the `Bilan` counts them. A map without a mesh (`maillage` nil, or no kept face in the frame)
gets `DegradationSansMaillage`. Heights and distances of the relief are game units, about 3 m each, not
the metres the rest of the module says.

`(*Relief).CalculeSols(ctx, maillage, garde)` fills `DonneesRelief.Floors` once `CalculeRelief` has run: the
kept faces that touch the frame as indexed vertices (x, y, z at a hundredth of a unit, world frame) and
triangles, the floors stacked per pixel (two floors closer than `FusionSols` count as one, a pixel keeps at
most `CouchesPile`, past that `DegradationPileTronquee`), and the detected storeys: `Niveaux` holds their
heights in game units, lowest first (the consumer ranks and names them), found as the peaks of the
histogram of floor heights and at least `EcartMinEtages` apart. A map without a mesh gets no floor and no
storey.

`CalculeRelief` leaves `DonneesRelief.Floors` and `DonneesRelief.Lines` empty: `CalculeSols` and
`CalculeTraits` fill them.

`(*Relief).CalculeTraits(ctx)` fills `DonneesRelief.Lines` from the quantized heights and the kept zone,
in pixels of the published frame: steps where two neighbouring pixels differ by more than `SeuilRupture`
(laid on the lattice between pixels, so that a closed step gives a closed loop and three steps meeting in a
cell share one junction), contour lines every `EquidistanceCourbes` on the heights smoothed over 5 x 5 pixels
where the slope reaches `PenteMinCourbe`, away from any step by more than `RayonSansCourbePresDUneRupture`
pixels (near a step the smoothing mixes both sides and would line every wall with contours), and the outline of the kept zone as closed rings; chained by
increasing node identifier (the output is the same to the byte from one run to the next), specks dropped
(`LongueurMinRupture` per connected group of steps, `LongueurMinCourbe` per contour, `AireMinAnneau` per
ring), simplified by Douglas-Peucker within `ToleranceTraits` pixels and written as tenths of a pixel, the
first point absolute and the next ones as offsets. No line carries a height: a cut by floor filters them
by its own mask, pixel by pixel.

Since v1.6.0 two more families read the floors, so `CalculeSols` must run before `CalculeTraits` (without
floors they stay empty), and are written the same way:

- `lines.treads` (`Contremarches`): the risers of a staircase. The navigation mesh smooths a staircase into a
  ramp and its steps jump less than `SeuilRupture`, so no step line shows them. A riser lies between two
  pixels whose top differs by more than `SeuilContremarche` (and at most `SeuilRupture`), where the floor seen
  on both sides is a mesh slope of at least `PenteMinContremarche` rising the same way, and where the jump is
  at least `RapportPalier` times what the slope rises there.
- `lines.under` (`Dessous`): the walls of a low floor that the top covers (a tunnel, under a bridge, the low
  storey of a building). A floor is covered where the top is at least `HauteurMinCouvert` above it, in a
  covered area at least `LargeurMinCouvert` wide; its wall lies where no floor of the neighbouring pixel is
  within `SeuilRupture` of it. The mouth of a tunnel, where the floor goes on in the open, is no wall.

Both keys are optional for a reader: a relief cooked before v1.6.0 lacks them and reads as empty;
`schemaVersion` stays 1.

The principles of the relief (height per pixel, shading, contour lines, cut by floor, stair treads and walls
of covered passages) and the starting
thresholds follow OpenSpartan Cartographer (Den, MIT license); the algorithm is written here, no code of
the original is copied.

### Plan per mode family

The plan comes from the navigation mesh alone, so it does not know the objects of the map variant. A variant
closes passages by mode: a door, a gate, a barrier or a player blocker tagged `<mode>_include` or
`<mode>_exclude` exists only in the modes its spawn rule allows (`mapvar.Object.SpawnsIn`). On Live Fire the
heavy door at the back stands in every mode but Infection.

`CalculePlanParMode(ctx, maillage, garde, variante, opts)` says, for each mode family, which faces of the
common plan (`garde`, the kept faces, nil for all) its closers cut off. A family is a radical of the closer
tags (`infection`, `ctf`, `firefight`...) or `FamilleAutresModes` (`"other_modes"`), the modes no tag of the
map names. For each family: the kept faces are sampled on a grid (`PasPlanParMode`, 0.1 m); a sample is
blocked by a closer whose volume cuts the body of a player standing on it (0.1 to 0.7 m above the floor);
two floods start from the spawn points active in the family, one blocked by the closers without a mode
filter, one blocked also by the tagged closers active in the family. A face is removed when the first flood
reaches it and the second reaches none of its samples. Team blockers are ignored (they close for one team
only); a closer without a mode filter removes nothing on its own; a floor no walk reaches from the spawn
points (a jump, a roof) is never removed.

The volume of a closer: a blocker takes the box its name gives (`Player Blocker 16x2x8`, tenths of a metre,
the first number along the left axis of the object), times the object's scale; a `Scalable` blocker needs
its reference dimensions (`OptionsPlanParMode.DimensionsDeReference`) and is counted without them. A door,
a gate or a barrier takes the box of its model at its pivot (`OptionsPlanParMode.BoitesDesModeles`): a gate
is placed by its hinge, so a box centred on its position would leave half of the doorway open.
`BoitesDesFermants(ctx, objets, idx, forge)` reads that table from the Forge modules (the same `ModuleIndex`
and definitions module as the Forge cooking). Without it, a door is a vertical cylinder of radius
`RayonFermantSansForme` and is counted.

The result, `PlanParMode`:

- `Familles`, the families that differ from the common plan, each a `RetraitFamille`: its name, its removed
  regions, their area (m2) and their share of the common plan. A region (`RegionRetiree`) lists its faces
  (indices of the mesh), its outline as wall edges `{x1, y1, x2, y2}` in world metres (the encoding of
  `PlanDesMurs`), its area, centre and bounds, and its reasons: the tagged closers that bound it
  (`RaisonRetrait`: object index, type, name, kind, tags, position).
- `Bilan`, the counts of the map (`BilanPlanParMode`): samples, kept faces, closers by sort (tagged, team,
  without volume, without model), spawn points off the plan, and one `BilanFamilleMode` per family evaluated
  with its status (`differente`, `identique`, `refusee`, `sans_apparition`), active closers, spawn points,
  area cut and removed.

`RetraitFamille.Garde(maillage, garde)` gives the kept faces of the family: `PlanPNG` and `PlanDesMurs` draw
its plan with it. `RetraitDuRadical(radical)` finds the family of a mode (none: the common plan);
`FamilleDuRadical` names it. Deciding which radical a played mode uses is the caller's business.

Safeguards. A region under `AireRegionRetireeMin` (1 m2) is ignored and counted. A family that would remove
more than `PartRetraitMax` (25 %) of the common plan is refused, counted and logged: its plan stays the common
plan; raise `OptionsPlanParMode.PartMax` to accept it. A family whose spawn points are all off the plan keeps
the common plan. Fallbacks, with a degradation in `Bilan.Degradation` and no error: no mesh, no variant, no
closer tagged by mode. A mesh whose faces point to missing vertices is an error, as for `PlanDesMurs`.

Measured on native maps: Live Fire removes 38.7 m2 (4.3 %) outside Infection, behind the heavy door and a
gate; Streets 55.0 m2 (7.0 %) outside Infection, two alleys; Aquarius, Recharge, Behemoth, Launch Site and
Bazaar remove nothing (their tagged closers stand off the mesh or cut no passage). The computation takes 0.1
to 0.6 s per map.

The principle (the plan shows where a player can go in the mode played) follows OpenSpartan Cartographer
(Den, MIT license); its generator is not public, the computation is written here.

## Reading game files

Since v1.5.0 the readers the renderer is made of are exported, so that a program that reads other
tag groups (materials, animations, weapons, an export to another format) builds on them instead of
copying them. They read; they decide nothing about a map.

- **Tags.** `MeilleurTagInfo(tag)` and `TagCandidates(tag)` read the header of a decompressed tag into a
  `TagInfo`, an opaque value read through its methods: `BlockAbs` and `BlockAbsSection` (position and size of a
  data-block), `SubBlockTarget` and `SousBlocsParOffset` (nested tag-blocks), `RootBlockIndex`, `RootBlockRefs`,
  `Octets` (the bytes), and the counts and table positions of the header (`NbBlocs`, `NbStructs`, `NbDeps`,
  `NbRefsDonnees`, `PosTableBlocs`, `PosTableStructs`, `TailleEntete`). `LiensBlocs` lists every tag-block
  reference of the struct table (`LienBloc`). The numbers of the format (record sizes, field offsets) are not
  exported: they are findings about the game, to state where you read them.
- **Models.** `RuntimeGeoAsset` (a `rtgo` or `mode` tag ready to decode) gains `Lods` and `ChooseLOD` (the levels
  of detail, `LodEntry`), `LitTriangles`, `LitParts` (the triangles per material, `PartMaillage`), `LitUV` and
  `LitUVs` (the three texture coordinate sets), `MeshAvecNormales` (the game's vertex normals),
  `DescripteurTampon` (the vertex buffer of a LOD at a given slot), `Tag`, `Geo`, `VertexDescs`, `IndexDescs` and
  `Remplace` (for a tag whose buffers live elsewhere). `Mesh` carries `Parts`, `UV` and, on request, `Normales`.
  `ModeGeoFromTagInfo`, `PremiereBoite`, `NouvelAsset` and `OuvreAsset` build assets; `ErrSansSections` names
  a render model with no geometry of its own.
- **Textures.** `LitBitmap(idx, id, side)` decodes a `bitm` tag at the largest mip level that fits `side`,
  `LitBitmapImages` the images of a multi-image bitmap side by side, `LitCoucheBitmap` one layer of a texture
  array, `LitEnteteBitmap` and `ProfondeurBitmap` the header. The pixels go through the `bitmapdecode` package:
  the format table of the engine (BCn, BC6H, the 16-bit and float formats), the 256-byte row pitch of the
  levels stored in a resource, and the tone mapping of the HDR formats to 8 bits. It depends on
  [`github.com/woozymasta/bcn`](https://github.com/woozymasta/bcn) (MIT, pure Go).
- **Scenario and Forge.** `ParcourtInstances` visits the visible instances of a structure with their decoded mesh and material list, `OuvreBSP` opens the index and the structures of a module, `RuntimeGeoAsset.HorsPasseVisible` says whether
  the game draws a mesh on screen, `ModuleIndex.Entree` gives the module and entry of a GlobalID,
  `RefsTypeesDuGroupe` reads the references of a Forge object definition as references (below), `ModeleParType`,
  `ModeleDuHlmt` and `ModeleParHlmtRecursif` resolve the model of an object, and `JumeauAny`,
  `CheminGeometrieForge` and `CheminDefinitionsForge` locate modules. `BSPInstances.Materiaux`,
  `BSPInstances.GlobalID` and `Noeud.InvAxes` and `InvPos` are new fields.

### Output changes in v1.6.0

- **Two types are no longer death volumes.** `TypesVolumesDeMort` keeps the death volume and the soft death
  volume (game object type 15). The light probe marker and the navigation mesh cutter left it: they have a model,
  so they are kept out of the drawing by their own rule and counted in `BilanCuisson.ObjetsOutilsEditeur`. The
  bounding to the death volumes (`RogneAuxVolumesDeMort`) is refused, with a degradation, when its box leaves an
  anchor outside: a death volume can bound a local hazard of a few metres. On the five maps measured that ask for
  the bounding, the frame and the three images do not change.
- **Forge objects are drawn at their scale.** `InstanceForge` applies `Object.Scale` per local axis. The Forge
  cooking also puts the pivot of a `rtgo` model back where the object's own `mode` has it, and draws a telescopic
  object at the size its type takes from the stored scale (rules measured by llampwall, installation-08). On eight
  Forge maps, the share of the navigation mesh covered by an object surface goes up on every map, to 87.6 % or
  more (The Pit: 28.3 to 99.8 %). The **Rendu** and **Relief** backgrounds of every Forge map change; the Plan,
  the frame and the calibration do not move on the three maps compared. Settings tuned on the scale-1 drawing
  (excluded types) should be checked again.
- **The relief data gain two families of lines.** `lines.treads` (stair risers) and `lines.under` (walls of
  covered passages), computed from the floors by `CalculeTraits` once `CalculeSols` has run; see the relief
  section. The other families, the image and `schemaVersion` (1) do not change. On Recharge: 40 risers
  (40 u) and 66 walls of covered passages (183 u), for 382 more points in the file.

### Output changes in v1.5.0

Two fixes change what the renderer produces; nothing else does.

- **The meshes of a `rtgo` are dequantized between the box of the tag.** v1.0 to v1.4 stretched each mesh
  between its own bounds (`Per Mesh Data`), which are the tight box of the mesh, not the range its 16-bit
  positions were quantized over: the game quantizes every mesh of a `rtgo` between the first `BoundingBoxBlock` of
  the tag. A mesh smaller than that box was enlarged and shifted towards a corner of its box. Measured on seven
  native maps (6 603 meshes), decoded between the box of the tag 97.6 % of the meshes fall back on their own
  bounds within 1 % of the diagonal, against 51.3 % for the old reading; and the world extent of the decoded
  vertices matches the box each instance declares in the structure, which neither reading uses to decode
  (instances off by more than a quarter of the diagonal: 4.6 % before, 0.0 % after, on one map's own
  module). The **Rendu** and **Relief** backgrounds of every native map change (about a tenth of the pixels on
  the two maps compared; Ridgeline draws 5 102 instances and sets 859 aside as scenery before, 4 861 and 1 100 after); the Forge maps whose
  objects have a `rtgo` model change less. The frame, the calibration and the clip frame did not move on those
  two maps. The **Plan** background and the wall plan are drawn from the navigation mesh alone and do not read these meshes.
  `RuntimeGeoAsset.Bounds` stays and now returns the box of the tag for a `rtgo` too (what is dequantized
  against); `BornesRendu` returns the tight bounds of the mesh. `RuntimeGeo.BoundsAbs` is set for a `rtgo` (it
  was -1), and a `rtgo` with no box is unreadable (none among the 5 521 opened on the seven maps measured).
- **The references of a Forge object definition are read as references.** A definition (`food`) took any 4-byte
  word equal to the GlobalID of a known tag for a reference. The value 121 of the property records of four
  generator types (weapon, grenade and equipment pads) is the GlobalID of a 114-triangle box of the globals, so
  each of those pads drew that box. A reference now also needs the fourCC of its group 12 bytes after the
  GlobalID. On the 4 235 definitions of the Forge module, 4 116 resolve the same model, 115 none, and four types
  lose the box. At most about a hundred small boxes disappear per Forge map (82 maps out of 94 are touched);
  `ObjetsDessines` goes down and `ObjetsSansModele` up by as much.

The JSON of `BSPInstances` gains `global_id` (and `materials` when an instance has some). With
files-reader v1.3.0 the entries of the `_hd1` companion of a module are read instead of failing (see its notes):
the fingerprints of `academy_weapon_drills` and `fo05_desert` in `TestEmpreinteLecteurDeModules` change for that
reason, and no map background does.

The scale of the Forge objects (the `.mvar` carries one per axis, `Object.Scale` in files-reader v1.3.0) is *not*
applied in v1.5.0 (it is from v1.6.0, above): `InstanceForge` still places objects at scale 1. Measured on six Forge maps against their navigation mesh
it improves three, worsens two and leaves one, because the game does not apply it alone (it picks the
representation, recentres the model on its origin and treats telescopic objects apart).

## Requirements

Go 1.26.11 (`go.mod`). cgo is required, transitively: `himodule` of `github.com/JGtm/halo-infinite-files-reader` links the C++
`ooz` decoder, so you need `CGO_ENABLED=1` and a C++ compiler (see the `github.com/JGtm/halo-infinite-files-reader`
README). A local Halo Infinite installation is needed to use the module, not to build it.

## License

AGPL-3.0, the repository license (`LICENSE`, `NOTICE` at the repository root). `himap` depends
on `github.com/JGtm/halo-infinite-files-reader`, which embeds the GPLv3 `ooz` decoder, so a binary that links `himap` is
GPL-3.0-compatible only; see `ooz/NOTICE.md` of `github.com/JGtm/halo-infinite-files-reader`. This is a summary, not legal advice.

The origin of the data files and the rights they do not carry are in [`NOTICE.md`](NOTICE.md).

## Contributing

Issues and pull requests on this repository. From the module directory: `go vet ./... && go test ./...`; the tests that read the game
sit behind the `gamefiles` build tag and take tens of minutes (`go test -tags gamefiles`). The
repository convention is French-language code comments and many French identifiers (`Rendu`,
`Ancres`, `Cuit...`), so expect them in the source. Design:
[ADR 0041](https://github.com/JGtm/LevelUp/blob/main/docs/adr/0041-go-modules-under-libs.md) (modules under `libs/`, before this repository was split out).

## Not affiliated

Not affiliated with Microsoft, 343 Industries or Halo Studios; use it within the game's terms
of service, on files from your own installation.
