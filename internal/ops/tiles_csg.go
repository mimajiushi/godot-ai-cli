package ops

// tilemapOps: TileMapLayer cell editing and queries.
func tilemapOps() []OpSpec {
	return []OpSpec{
		{
			Domain: "tilemap", Name: "set-cell", PluginCommand: "tilemap_set_cell",
			Summary: "Set one tile cell",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "TileMapLayer node path"),
				pi("source-id", "source_id", true, "", "TileSet source id (-1 clears the cell)"),
				pi("atlas-col", "atlas_col", true, "", "Atlas column"),
				pi("atlas-row", "atlas_row", true, "", "Atlas row"),
				pi("map-x", "map_x", true, "", "Cell x"),
				pi("map-y", "map_y", true, "", "Cell y"),
			},
		},
		{
			Domain: "tilemap", Name: "set-cells-rect", PluginCommand: "tilemap_set_cells_rect",
			Summary: "Fill a rectangle of cells with one tile",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "TileMapLayer node path"),
				pi("source-id", "source_id", true, "", "TileSet source id"),
				pi("atlas-col", "atlas_col", true, "", "Atlas column"),
				pi("atlas-row", "atlas_row", true, "", "Atlas row"),
				pi("rect-x", "rect_x", true, "", "Rectangle origin x"),
				pi("rect-y", "rect_y", true, "", "Rectangle origin y"),
				pi("rect-w", "rect_w", true, "", "Rectangle width in cells"),
				pi("rect-h", "rect_h", true, "", "Rectangle height in cells"),
			},
		},
		{
			Domain: "tilemap", Name: "clear", PluginCommand: "tilemap_clear",
			Summary: "Clear all cells of a TileMapLayer",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "TileMapLayer node path"),
			},
		},
		{
			Domain: "tilemap", Name: "get-cells", PluginCommand: "tilemap_get_cells",
			Summary: "List the used cells of a TileMapLayer",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("path", "path", true, "", "TileMapLayer node path"),
			},
		},
	}
}

// tilesetOps: TileSet atlas inspection.
func tilesetOps() []OpSpec {
	return []OpSpec{
		{
			Domain: "tileset", Name: "create-atlas", PluginCommand: "tileset_create_atlas",
			Summary: "Build and save a TileSet containing one native atlas source",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("resource-path", "resource_path", true, "", "res:// .tres or .res output path"),
				ps("texture-path", "texture_path", true, "", "res:// path of the atlas Texture2D"),
				pj("tile-size", "tile_size", true, `JSON {"x":..,"y":..} tile size in pixels`),
				pj("tiles", "tiles", true, `JSON array of {"coords":{"x":..,"y":..},"size":{"x":..,"y":..}}`),
				pi("source-id", "source_id", false, "0", "Nonnegative atlas source id"),
				pj("margins", "margins", false, `JSON {"x":..,"y":..} atlas margins (default: zero)`),
				pj("separation", "separation", false, `JSON {"x":..,"y":..} tile separation (default: zero)`),
				pb("overwrite", "overwrite", false, "false", "Replace the entire existing TileSet while retaining its UID"),
			},
		},
		{
			Domain: "tileset", Name: "get-atlas-tiles", PluginCommand: "tileset_get_atlas_tiles",
			Summary: "List the tiles of a TileSet atlas source",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("tileset-path", "tileset_path", true, "", "res:// path of the TileSet"),
				pi("source-id", "source_id", true, "", "Atlas source id"),
			},
		},
		{
			Domain: "tileset", Name: "get-atlas-image", PluginCommand: "tileset_get_atlas_image",
			Summary: "Read a TileSet atlas image",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("tileset-path", "tileset_path", true, "", "res:// path of the TileSet"),
				pi("source-id", "source_id", true, "", "Atlas source id"),
				pi("max-size", "max_size", false, "0", "Pixel cap for the returned image (0 = full size)"),
			},
		},
		{
			Domain: "tileset", Name: "add-physics-layer", PluginCommand: "tileset_add_physics_layer",
			Summary: "Add a physics layer to a TileSet",
			Timeout: DefaultTimeout, Write: true,
			ResponseNote: `{"physics_layers_count"}`,
			Params: []ParamSpec{
				ps("resource", "resource", true, "", "res:// path of the TileSet .tres"),
				pi("collision-layer", "collision_layer", false, "1", "Collision layer bits of the new physics layer"),
				pi("collision-mask", "collision_mask", false, "1", "Collision mask bits of the new physics layer"),
			},
		},
		{
			Domain: "tileset", Name: "set-tile-collision", PluginCommand: "tileset_set_tile_collision",
			Summary: "Set a collision polygon on one atlas tile of a TileSet",
			Timeout: DefaultTimeout, Write: true,
			ResponseNote: `{"points"}`,
			DocNote:      "Example: `tileset set-tile-collision --resource res://tiles.tres --source 0 --atlas-coords 2,3 --points \"0,0 16,0 16,16 0,16\"` adds a full-tile square on physics layer 0.",
			Params: []ParamSpec{
				ps("resource", "resource", true, "", "res:// path of the TileSet .tres"),
				pi("source", "source", true, "", "Atlas source id"),
				ps("atlas-coords", "atlas_coords", true, "", `Tile atlas coordinates as "x,y"`),
				ps("points", "points", true, "", `Polygon points as "x,y x,y ..." (at least 3)`),
				pi("layer", "layer", false, "0", "Physics layer index"),
			},
		},
	}
}

// gridmapOps: GridMap item editing and queries.
func gridmapOps() []OpSpec {
	return []OpSpec{
		{
			Domain: "gridmap", Name: "set-item", PluginCommand: "gridmap_set_item",
			Summary: "Set one GridMap cell item",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "GridMap node path"),
				pi("item", "item", true, "", "MeshLibrary item id (-1 clears the cell)"),
				pi("map-x", "map_x", true, "", "Cell x"),
				pi("map-y", "map_y", true, "", "Cell y"),
				pi("map-z", "map_z", true, "", "Cell z"),
				pi("orientation", "orientation", false, "0", "Cell orientation code"),
			},
		},
		{
			Domain: "gridmap", Name: "fill", PluginCommand: "gridmap_fill",
			Summary: "Fill a box of GridMap cells with one item",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "GridMap node path"),
				pi("item", "item", true, "", "MeshLibrary item id"),
				pi("rect-x", "rect_x", true, "", "Box origin x"),
				pi("rect-y", "rect_y", true, "", "Box origin y"),
				pi("rect-z", "rect_z", true, "", "Box origin z"),
				pi("rect-w", "rect_w", true, "", "Box width in cells"),
				pi("rect-h", "rect_h", true, "", "Box height in cells"),
				pi("rect-d", "rect_d", true, "", "Box depth in cells"),
				pi("orientation", "orientation", false, "0", "Cell orientation code"),
			},
		},
		{
			Domain: "gridmap", Name: "clear", PluginCommand: "gridmap_clear",
			Summary: "Clear all cells of a GridMap",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "GridMap node path"),
			},
		},
		{
			Domain: "gridmap", Name: "get-used-cells", PluginCommand: "gridmap_get_used_cells",
			Summary: "List the used cells of a GridMap",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("path", "path", true, "", "GridMap node path"),
			},
		},
		{
			Domain: "gridmap", Name: "list-library-items", PluginCommand: "gridmap_list_library_items",
			Summary: "List the MeshLibrary items available to a GridMap",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("path", "path", true, "", "GridMap node path"),
			},
		},
	}
}

// csgOps: CSG shape creation and boolean operations.
func csgOps() []OpSpec {
	return []OpSpec{
		{
			Domain: "csg", Name: "create", PluginCommand: "csg_create",
			Summary: "Create a CSG shape node",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("parent-path", "parent_path", true, "", "Parent node path"),
				ps("name", "name", false, "", "Node name (default: shape-derived)"),
				ps("shape", "shape", false, "box", "box | sphere | cylinder | torus | polygon | combiner"),
				ps("operation", "operation", false, "union", "union | intersection | subtraction"),
			},
		},
		{
			Domain: "csg", Name: "bake-mesh", PluginCommand: "csg_bake_mesh",
			Summary: "Bake a root CSGShape3D's evaluated geometry into a new ArrayMesh resource file",
			Timeout: BulkBakeTimeout, Write: true,
			ResponseNote: `{"resource_path","path","surface_count","material_override_applied","overwritten":false,"undoable":false,"reason","cleanup":{"rm":[resource_path]}}` +
				` — resource_path is the saved .tres/.res file path while path is the CSG ROOT NODE's scene path (do not confuse them); surface_count is the number of surfaces written to the deep-copied ArrayMesh; material_override_applied reports whether --apply-material-override was applied.`,
			DocNote: "Bakes a root `CSGShape3D` (`shape.bake_static_mesh()`, in local coordinates, then deep-duplicated with its embedded resources) into a NEW `ArrayMesh` resource on disk via `McpResourceIO.save_to_disk(overwrite=false)`. " +
				"`path` must resolve inside the edited scene to a `CSGShape3D` whose `is_root_shape()` is true — nested CSG child shapes are refused (`INVALID_PARAMS` with `error.data.root_path` naming the containing root to bake instead). " +
				"`resource_path` is REQUIRED and must be a `res://` path ending in `.tres` or `.res` (case-insensitive extension — `.mesh` is rejected with `VALUE_OUT_OF_RANGE`; there is no `.mesh` support here). " +
				"OVERWRITE RULE: `resource_path` must NOT already exist — if a file or directory already exists at `resource_path`, the call fails with `INVALID_PARAMS` (\"Choose a new resource_path; ... already exists\"); there is NO `overwrite` parameter and overwrite is re-checked right before commit. " +
				"`apply_material_override` (optional bool, omitted when flag not passed, default false): when true, the root shape's `material_override` (deep-copied if built-in/local, else shared reference) is applied uniformly to EVERY surface of the output ArrayMesh; when false, the evaluated CSG surface materials are kept. If the CSG root evaluates to 0 surfaces → `VALUE_OUT_OF_RANGE`. " +
				"Readiness: refuses filesystem scanning/importing (`EDITOR_NOT_READY` with `sub_code=\"EDITOR_IMPORTING\"`, retryable:true) and playing (`EDITOR_NOT_READY` with `sub_code=\"EDITOR_PLAYING\"`, retryable:false), and any scene/tab change or concurrent CSG mutation during baking (`EDITED_SCENE_MISMATCH`). " +
				"Deferred across a frame boundary with a 30s plugin budget (`_BAKE_DEFERRED_TIMEOUT_MS=30000`); CLI timeout is `BulkBakeTimeout` (32s = 30s + 2s, upstream `CSG_BAKE_TIMEOUT_SEC`). " +
				"`batch execute` CANNOT run `csg_bake_mesh` (it is in `FORBIDDEN_SUBCOMMANDS` because it waits for a frame and has no completion channel inside a batch) — call `csg bake-mesh` directly. If a failure reports `error.data.disk_committed: true`, the file was already written — clean it up via the returned/hinted path instead of retrying.",
			Params: []ParamSpec{
				ps("path", "path", true, "", "Scene path of the root CSGShape3D to bake (must be a root shape, not nested CSG child)"),
				ps("resource-path", "resource_path", true, "", "Destination res:// .tres or .res resource path for the baked ArrayMesh (must be a NEW path; refuses overwrite when a file/dir already exists, no overwrite flag)"),
				ps("scene-file", "scene_file", false, "", "Optional scene file path context (expected edited scene guard)"),
				pb("apply-material-override", "apply_material_override", false, "", "Bake material overrides from CSG children (omitted when not passed)"),
			},
		},
		{
			Domain: "csg", Name: "set-operation", PluginCommand: "csg_set_operation",
			Summary: "Change a CSG node's boolean operation",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "CSG node path"),
				ps("operation", "operation", true, "", "union | intersection | subtraction"),
			},
		},
	}
}
