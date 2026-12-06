package himap_test

import (
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"log"
	"os"

	"github.com/JGtm/halo-infinite-files-reader/himodule"
	"github.com/JGtm/halo-infinite-files-reader/mapvar"
	"github.com/JGtm/halo-infinite-map-images/himap"
)

// Render the top-down background image of a native map from its .module. The caller supplies the
// anchors (world positions of the map objectives): they frame the image and calibrate the play
// level. The map catalogue that knows those positions is not part of this module.
func ExampleCuitCarteNative() {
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
}

// Cook a native map clipped to its navigation mesh. The mesh lives in the map's `any` module,
// the geometry in its `pc` module; ErrSansMaillage means the map has no mesh (two maps do), in
// which case the cooking simply runs without one.
func ExampleChargeMaillageNatif() {
	ctx := context.Background()
	deploy := "/path/to/Halo Infinite/deploy" // your install's deploy folder, or let himap.DeployRoot discover it
	maillage, bilan, err := himap.ChargeMaillageNatif(ctx, deploy, "ctf_bazaar")
	if err != nil && !errors.Is(err, himap.ErrSansMaillage) {
		log.Fatal(err)
	}
	log.Printf("%d secondary meshes ignored, %d unreadable", bilan.Secondaires, bilan.Illisibles)

	r, _, err := himap.CuitCarteNative(ctx, himap.OptionsCuisson{
		RacineDeploy: deploy,
		CheminModule: deploy + "/pc/levels/multi/ctf_bazaar/ctf_bazaar-rtx-new.module",
		Ancres:       [][3]float64{{-22.8, 0.2, 3.1}, {22.6, 0.2, 3.1}, {0.0, -7.7, 2.3}}, // objectives, world metres
		// Reference surface from the mesh, matter further than 0.5 m from it erased, holes inside
		// the silhouette (rocks, pillars) kept.
		Navmesh: himap.OptionsNavmesh{Maillage: maillage, Rogne: true, Mode: himap.ModeSilhouette, Marge: 0.5},
	})
	if err != nil {
		log.Fatal(err)
	}
	// The "plan" look is flat fill plus an outline: it shows what the clipping kept.
	_ = himap.FondPNG(r, r.NX, r.NY, nil, himap.StylePlan)

	// The mesh edges seen by one face only are the walls of the floor plan, in world metres.
	plan, err := himap.PlanDesMurs(maillage, nil)
	if err != nil {
		log.Fatal(err)
	}
	for _, a := range plan.Aretes {
		_ = a // {x1, y1, x2, y2}
	}
	log.Printf("%d wall edges for %d faces", len(plan.Aretes), plan.Faces)

	// The same plan as an image, with the frame and calibration of the background so that the
	// two overlay.
	if _, err := himap.PlanPNG(maillage, nil, himap.CalageFondDuRendu(r)); err != nil {
		log.Fatal(err)
	}
}

// Offer the user the installations of this machine. CandidatsInstallation lists where the game
// may be for a store, validates nothing and reads no environment variable; ValideDeploy then
// keeps the folders that really are a `deploy` root. A read error (registry, libraryfolders.vdf)
// does not stop the search: it comes back next to the candidates found, for the caller to log.
func ExampleCandidatsInstallation() {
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
}

// Compute the relief of a cooked map in the frame of the background that is published: the height of
// the top of every pixel on 16 bits, two flags, the kept zone, and the data of the `.relief.json` file.
// The mesh (nil for a map that has none) and its kept faces come from the same call as the plan; the
// frame is the one the background's sidecar records.
func ExampleCalculeRelief() {
	ctx := context.Background()
	deploy := "/path/to/Halo Infinite/deploy" // your install's deploy folder, or let himap.DeployRoot discover it
	// Objectives, world metres.
	anchors := [][3]float64{{-22.8, 0.2, 3.1}, {22.6, 0.2, 3.1}, {0.0, -7.7, 2.3}}
	maillage, _, err := himap.ChargeMaillageNatif(ctx, deploy, "ctf_bazaar")
	if err != nil && !errors.Is(err, himap.ErrSansMaillage) {
		log.Fatal(err)
	}
	r, _, err := himap.CuitCarteNative(ctx, himap.OptionsCuisson{
		RacineDeploy: deploy,
		CheminModule: deploy + "/pc/levels/multi/ctf_bazaar/ctf_bazaar-rtx-new.module",
		Ancres:       anchors,
		Echelle:      0.034,
		Navmesh:      himap.OptionsNavmesh{Maillage: maillage, Rogne: true, Mode: himap.ModeSilhouette},
	})
	if err != nil {
		log.Fatal(err)
	}
	// The faces that form the arena; the render's matter stands in for the published background's.
	matiere := func(x, y float64) bool { return true }
	garde := himap.ComposantesRetenues(maillage, anchors, matiere).Garde
	// The frame of the published background, as its sidecar records it.
	published := himap.CalageFond{OrigineX: -30.2, OrigineY: 16.4, MetresParPixel: 0.034, Largeur: 1500, Hauteur: 1100}

	rel, err := himap.CalculeRelief(ctx, r, maillage, garde, published)
	if errors.Is(err, himap.ErrEchelleDifferente) {
		log.Fatal("the background was cooked at another scale: cook it again, do not force the relief")
	}
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("%.1f %% of the zone takes its height from the mesh, %d pixels of the frame lie outside the cooked grid",
		100*rel.Bilan.PartMaillage, rel.Bilan.HorsGrille)

	// The floors first, then the lines: the stair treads and the walls of covered passages read the floors.
	if err := rel.CalculeSols(ctx, maillage, garde); err != nil {
		log.Fatal(err)
	}
	traits, err := rel.CalculeTraits(ctx)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("%d steps, %d stair treads, %d walls of covered passages",
		traits.Ruptures.Polylignes, traits.Contremarches.Polylignes, traits.Dessous.Polylignes)

	// rel.Image is lossless-encoded (PNG or WebP) as is; rel.Donnees is the JSON.
	out, err := os.Create("bazaar.relief.png")
	if err != nil {
		log.Fatal(err)
	}
	defer out.Close()
	if err := png.Encode(out, rel.Image); err != nil {
		log.Fatal(err)
	}
	data, err := json.Marshal(rel.Donnees)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("bazaar.relief.json", data, 0o644); err != nil {
		log.Fatal(err)
	}
}

// Compute what the closers of each mode family remove from the common plan, then draw the plan of the
// family of the mode played. The map variant (its `.mvar` bytes) gives the closers and the spawn points;
// the Forge modules give the model box of the doors, gates and barriers, which are placed by their pivot.
func ExampleCalculePlanParMode() {
	ctx := context.Background()
	deploy := "/path/to/Halo Infinite/deploy" // your install's deploy folder
	maillage, _, err := himap.ChargeMaillageNatif(ctx, deploy, "ctf_bazaar")
	if err != nil && !errors.Is(err, himap.ErrSansMaillage) {
		log.Fatal(err)
	}
	var raw []byte // the bytes of the map variant, read by the files reader
	variante, err := mapvar.Parse(raw)
	if err != nil {
		log.Fatal(err)
	}
	var spawns [][3]float64
	for _, o := range variante.Objects {
		if o.Type() == mapvar.ObjectTypeSpawnPoint {
			spawns = append(spawns, [3]float64{o.Pos.X, o.Pos.Y, o.Pos.Z})
		}
	}
	garde := himap.ComposantesRetenues(maillage, spawns, nil).Garde

	// The model box of the closers that are not blockers, read once per map.
	idx, err := himap.NewModuleIndex(himap.CheminDefinitionsForge(deploy), himap.CheminGeometrieForge(deploy),
		deploy+"/pc/globals/common-rtx-new.module")
	if err != nil {
		log.Fatal(err)
	}
	defer idx.Close()
	forge, err := himodule.Open(himap.CheminDefinitionsForge(deploy))
	if err != nil {
		log.Fatal(err)
	}
	defer forge.Close()
	boites := himap.BoitesDesFermants(ctx, variante.Objects, idx, forge)

	plan, err := himap.CalculePlanParMode(ctx, maillage, garde, variante, himap.OptionsPlanParMode{BoitesDesModeles: boites})
	if err != nil {
		log.Fatal(err)
	}
	if plan.Bilan.Degradation != "" {
		log.Print(plan.Bilan.Degradation) // no mesh, no variant or no closer tagged by mode: common plan only
	}
	for _, f := range plan.Familles {
		log.Printf("family %s removes %.1f m2 (%.1f %%) in %d regions", f.Famille, f.Aire, 100*f.Part, len(f.Regions))
	}

	// The mode played, as the radical of the closer tags ("infection", "ctf", ...).
	retrait, ok := plan.RetraitDuRadical("infection")
	g := garde
	if ok {
		g = retrait.Garde(maillage, garde)
	}
	if _, err := himap.PlanPNG(maillage, g, himap.CalageFond{OrigineX: -30.2, OrigineY: 16.4, MetresParPixel: 0.034,
		Largeur: 1500, Hauteur: 1100}); err != nil {
		log.Fatal(err)
	}
}

// Decode a texture of the game: index the modules that hold it, then read the `bitm` tag at the largest
// mip level whose longest side fits the given size. The pixels are decoded by the bitmapdecode package.
func ExampleLitBitmap() {
	deploy := "/path/to/Halo Infinite/deploy" // your install's deploy folder
	idx, err := himap.NewModuleIndex(deploy + "/pc/globals/common-rtx-new.module")
	if err != nil {
		log.Fatal(err)
	}
	defer idx.Close()
	const bitmap = 0x12345678 // GlobalID of a `bitm` tag, placeholder
	tex, err := himap.LitBitmap(idx, bitmap, 512)
	if err != nil {
		log.Fatal(err) // himap.ErrFormatBitmap: a pixel format the decoder does not read
	}
	b := tex.Image.Bounds()
	log.Printf("%dx%d, one channel: %v", b.Dx(), b.Dy(), tex.Monocanal)
}

// Read the header of a decompressed tag, then walk it: the root data-block and one of its nested
// tag-blocks. TagInfo is read-only; the numbers of the format (here the field offset) are yours to state.
func ExampleMeilleurTagInfo() {
	var raw []byte // the decompressed bytes of a tag, from ModuleIndex.Extract
	ti, err := himap.MeilleurTagInfo(raw)
	if err != nil {
		log.Fatal(err)
	}
	root, err := ti.RootBlockIndex()
	if err != nil {
		log.Fatal(err)
	}
	const fieldOffset = 0x48 // offset of a tag-block field in the root struct, placeholder
	nested := ti.SubBlockTarget(root, fieldOffset)
	abs, size := ti.BlockAbs(nested)
	if abs < 0 || abs+size > len(ti.Octets()) {
		log.Fatal("block outside the tag")
	}
	log.Printf("block %d: %d bytes at %d", nested, size, abs)
}

// Decode a mesh of a `rtgo` with its texture coordinates and its normals, in the local frame of its
// instance. Mesh returns nil for a mesh with no usable geometry, which is a normal case.
func ExampleRuntimeGeoAsset_MeshAvecNormales() {
	var tag, blob []byte // a `rtgo` tag and its resource blob, from ModuleIndex.ExtractWithResources
	a, err := himap.NewRuntimeGeoAsset(tag, blob)
	if err != nil {
		log.Fatal(err)
	}
	for k := 0; k < a.MeshCount(); k++ {
		m := a.MeshAvecNormales(k)
		if m == nil {
			continue
		}
		log.Printf("mesh %d: %d vertices, %d triangles, %d parts, normals: %v, first texture set: %v",
			k, len(m.Vertices), len(m.Triangles), len(m.Parts), m.Normales != nil, m.UV[0] != nil)
	}
}
