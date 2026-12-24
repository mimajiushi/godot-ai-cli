package ops

// themeOps: theme resources and styleboxes.
func themeOps() []OpSpec {
	return []OpSpec{
		{
			Domain: "theme", Name: "create", PluginCommand: "create_theme",
			Summary: "Create a Theme resource file",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "res:// path of the new theme"),
				pb("overwrite", "overwrite", false, "false", "Replace an existing file"),
			},
		},
		{
			Domain: "theme", Name: "set-color", PluginCommand: "theme_set_color",
			Summary: "Set a color item on a theme",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("theme-path", "theme_path", true, "", "res:// path of the theme"),
				ps("class-name", "class_name", true, "", "Control class, e.g. Label"),
				ps("name", "name", true, "", "Item name, e.g. font_color"),
				pj("value", "value", true, `Color as JSON, e.g. "#ff0000" or {"r":1,"g":0,"b":0,"a":1}`),
			},
		},
		{
			Domain: "theme", Name: "set-constant", PluginCommand: "theme_set_constant",
			Summary: "Set a constant item on a theme",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("theme-path", "theme_path", true, "", "res:// path of the theme"),
				ps("class-name", "class_name", true, "", "Control class"),
				ps("name", "name", true, "", "Item name"),
				pi("value", "value", true, "", "Constant value"),
			},
		},
		{
			Domain: "theme", Name: "set-font-size", PluginCommand: "theme_set_font_size",
			Summary: "Set a font size item on a theme",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("theme-path", "theme_path", true, "", "res:// path of the theme"),
				ps("class-name", "class_name", true, "", "Control class"),
				ps("name", "name", true, "", "Item name, e.g. font_size"),
				pi("value", "value", true, "", "Font size in pixels"),
			},
		},
		{
			Domain: "theme", Name: "set-stylebox-flat", PluginCommand: "theme_set_stylebox_flat",
			Summary: "Set a StyleBoxFlat item on a theme",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("theme-path", "theme_path", true, "", "res:// path of the theme"),
				ps("class-name", "class_name", true, "", "Control class"),
				ps("name", "name", true, "", "Item name, e.g. panel"),
				pj("bg-color", "bg_color", false, "Background color (JSON)"),
				pj("border-color", "border_color", false, "Border color (JSON)"),
				pj("border", "border", false, `JSON {"left":..,"right":..,"top":..,"bottom":..} widths`),
				pj("corners", "corners", false, "JSON corner radii object"),
				pj("margins", "margins", false, "JSON content margins object"),
				pj("shadow", "shadow", false, "JSON shadow settings object"),
				pb("anti-aliasing", "anti_aliasing", false, "", "Enable anti-aliasing"),
			},
		},
		{
			Domain: "theme", Name: "apply", PluginCommand: "apply_theme",
			Summary: "Apply a theme to a Control node (empty theme-path clears)",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("node-path", "node_path", true, "", "Scene path of the Control"),
				ps("theme-path", "theme_path", false, "", "res:// path of the theme"),
			},
		},
		{
			// 上游 v4.2.x 新增：theme 的 font/icon 资源槽与 stylebox 纹理。
			Domain: "theme", Name: "set-font", PluginCommand: "theme_set_font",
			Summary: "Assign a Font resource to a theme font slot (button/body/heading fonts)",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("theme-path", "theme_path", true, "", "res:// path of the theme"),
				ps("class-name", "class_name", true, "", "Control class"),
				ps("name", "name", true, "", "Item name, e.g. font"),
				ps("font-path", "font_path", true, "", "res:// path of the Font resource"),
			},
		},
		{
			Domain: "theme", Name: "set-icon", PluginCommand: "theme_set_icon",
			Summary: "Assign a Texture2D to a theme icon slot (checkbox marks, dropdown arrows)",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("theme-path", "theme_path", true, "", "res:// path of the theme"),
				ps("class-name", "class_name", true, "", "Control class"),
				ps("name", "name", true, "", "Item name, e.g. checked"),
				ps("texture-path", "texture_path", true, "", "res:// path of the Texture2D"),
			},
		},
		{
			Domain: "theme", Name: "set-stylebox-texture", PluginCommand: "theme_set_stylebox_texture",
			Summary: "Set a texture on a theme's StyleBoxTexture item",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("theme-path", "theme_path", true, "", "res:// path of the theme"),
				ps("class-name", "class_name", true, "", "Control class"),
				ps("name", "name", true, "", "Item name, e.g. panel"),
				ps("texture-path", "texture_path", true, "", "res:// path of the Texture2D"),
			},
		},
		{
			// 上游 v4.2.x 新增：按节点覆盖 stylebox（不改 theme 资源本身）。
			Domain: "theme", Name: "stylebox-override", PluginCommand: "theme_stylebox_override",
			Summary: "Override one Control node's theme stylebox slot with a patched StyleBoxFlat",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "Scene path of the Control node"),
				ps("slot", "slot", true, "", "Theme stylebox slot, e.g. panel/normal/pressed"),
				pj("patch", "patch", true, `StyleBoxFlat property patch, e.g. {"corners":{"top_left":0},"anti_aliasing":false} (valid keys: bg_color, border_color, border, corners, margins, shadow, anti_aliasing; corners/margins are nested objects; unknown keys rejected)`),
				pb("fresh", "fresh", false, "false", "Start from a blank StyleBoxFlat instead of the slot's current stylebox"),
			},
			ResponseNote: `{"path","slot","stylebox_class","overrode_existing","fresh","undoable"}`,
			DocNote:      "Without `--fresh` the node's resolved stylebox for the slot is the BASE and the patch is applied on top of it: the base comes from the default theme (or the node's own inherited theme), so visual parameters the patch does not mention — notably `corner_radius_*` and `content_margin_*` on a ProgressBar — are inherited silently. Pass `--fresh` to start from an empty `StyleBoxFlat` instead, which is what pixel-art UI needs (a 48x7 bar must not inherit a 6 px corner radius); `--fresh` does not consult the theme at all. An unknown/typo'd slot is NOT an error on either path: with `--fresh` the override is built from blank, and without it `Control.get_theme_stylebox()` never returns null either — it falls back to ThemeDB's engine fallback stylebox, so the override ends up a copy of that fallback (check `has_theme_stylebox()` yourself if you need to know whether a slot is really themed). Existing behavior without the flag is unchanged. `overrode_existing` reports whether the node already had an override for the slot (it is about the node, not about the theme base).",
		},
	}
}

// uiOps: Control layout, text, anchors, and draw recipes.
func uiOps() []OpSpec {
	return []OpSpec{
		{
			Domain: "ui", Name: "set-anchor-preset", PluginCommand: "set_anchor_preset",
			Summary: "Apply an anchor preset to a Control",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "Scene path of the Control"),
				ps("preset", "preset", true, "", "full_rect | center | top_left | ..."),
				ps("resize-mode", "resize_mode", false, "minsize", "minsize | keep_size"),
				pi("margin", "margin", false, "0", "Margin applied with the preset"),
			},
		},
		{
			Domain: "ui", Name: "set-text", PluginCommand: "set_text",
			Summary: "Set the text of a Label/Button/RichTextLabel",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "Scene path of the Control"),
				ps("text", "text", true, "", "Text content"),
			},
		},
		{
			Domain: "ui", Name: "build-layout", PluginCommand: "build_layout",
			Summary: "Build a Control subtree from a declarative layout tree",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				pj("tree", "tree", true, "JSON layout tree object"),
				ps("parent-path", "parent_path", false, "", "Parent node path (default: scene root)"),
			},
		},
		{
			Domain: "ui", Name: "draw-recipe", PluginCommand: "control_draw_recipe",
			Summary: "Apply a custom-draw recipe to a Control",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "Scene path of the Control"),
				pj("ops", "ops", true, "JSON array of draw operations"),
				pb("clear-existing", "clear_existing", false, "true", "Replace existing draw operations"),
			},
		},
		{
			// 上游 v4.2.x 新增：RichTextLabel 的 bbcode 文本设置。
			Domain: "ui", Name: "set-richtext", PluginCommand: "set_richtext",
			Summary: "Set the BBCode text of a RichTextLabel",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "Scene path of the RichTextLabel"),
				ps("text", "text", true, "", "BBCode text content"),
			},
		},
	}
}

// resourceOps: generic resource search/load/create plus the typed creators
// (upstream folds curve/environment/physics_shape/texture creators into
// resource_manage).
func resourceOps() []OpSpec {
	return []OpSpec{
		{
			Domain: "resource", Name: "search", PluginCommand: "search_resources",
			Summary: "Search resources by type and path prefix",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("type", "type", false, "", "Resource type filter"),
				ps("path", "path", false, "", "res:// path prefix filter"),
				pi("offset", "offset", false, "0", "Skip this many matches"),
				pi("limit", "limit", false, "100", "Maximum matches to return"),
			},
		},
		{
			Domain: "resource", Name: "load", PluginCommand: "load_resource",
			Summary: "Load a resource and read its properties",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("path", "path", true, "", "res:// path"),
			},
		},
		{
			Domain: "resource", Name: "assign", PluginCommand: "assign_resource",
			Summary: "Assign a resource to a node's property",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "Scene path of the node"),
				ps("property", "property", true, "", "Property name"),
				ps("resource-path", "resource_path", true, "", "res:// path of the resource"),
			},
		},
		{
			Domain: "resource", Name: "get-info", PluginCommand: "get_resource_info",
			Summary: "Inspect a resource class (properties and defaults)",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("type", "type", true, "", "Resource class name"),
			},
		},
		{
			// 上游 v4.2.x 新增：检视节点原生 Resource 属性的活对象图
			// （bounded output，depth 0..3）。
			Domain: "resource", Name: "inspect", PluginCommand: "inspect_resource",
			Summary: "Inspect the live native resource graph behind a node's built-in Resource property",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("node-path", "node_path", true, "", "Scene path of the node"),
				ps("property", "property", true, "", "Native Resource property name on the node's class"),
				pi("depth", "depth", false, "2", "Sub-resource recursion depth (0-3)"),
			},
		},
		{
			// 需求 R-1：往节点槽位上*已有*的资源写字段（例如内联
			// ShaderMaterial 的 resource_local_to_scene）。此前只有
			// resource inspect（读）而没有对应的写入口。
			Domain: "resource", Name: "set-property", PluginCommand: "resource_set_property",
			Summary: "Set one property on the Resource held by a node's property slot",
			Timeout: DefaultTimeout, Write: true,
			ResponseNote: `{"node_path","property","slot","resource_property","resource_class","old_value","new_value","undoable"}`,
			Params: []ParamSpec{
				ps("node-path", "node_path", true, "", "Scene path of the node"),
				ps("property", "property", true, "", "Node property holding the Resource, e.g. material"),
				ps("resource-property", "resource_property", true, "", "Property on that Resource, e.g. resource_local_to_scene"),
				pj("value", "value", true, "JSON value"),
				ps("slot", "slot", false, "override", "Slot fallback when --property is omitted (override | surface_0 | ...)"),
			},
		},
		{
			Domain: "resource", Name: "create", PluginCommand: "create_resource",
			Summary: "Create a resource, optionally saved and/or assigned",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("type", "type", true, "", "Resource class name"),
				pj("properties", "properties", false, "JSON object of property names to values"),
				ps("path", "path", false, "", "Node path when assigning"),
				ps("property", "property", false, "", "Property when assigning"),
				ps("resource-path", "resource_path", false, "", "res:// path to save to"),
				pb("overwrite", "overwrite", false, "false", "Replace an existing file"),
			},
			// CLI 侧文件载荷通道（需求 resource-create-payload-file）：Windows
			// PowerShell 5.1 会剥掉原生传参里 --properties 的内嵌双引号，三种
			// 转义写法全失败；文件通道与 batch execute --file 同模式，绕开 shell。
			CLIFlags: []CLIFlagSpec{
				cls("properties-file", "", `read the "properties" JSON object from this UTF-8 file (a leading BOM is tolerated) instead of --properties; an explicit --properties flag still wins`),
			},
		},
		{
			Domain: "resource", Name: "create-sprite-frames", PluginCommand: "create_sprite_frames",
			Summary: "Build and save a SpriteFrames resource from animations and texture frames",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("resource-path", "resource_path", true, "", "res:// .tres or .res output path"),
				pj("animations", "animations", true, `JSON array of {"name","fps","loop_mode","frames":[...]}`),
				pb("overwrite", "overwrite", false, "false", "Replace the entire existing resource while retaining its UID"),
			},
		},
		{
			Domain: "resource", Name: "set-properties", PluginCommand: "set_resource_properties",
			Summary: "Patch an existing native .tres/.res resource without resetting omitted values",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "res:// path of an existing non-imported .tres or .res resource"),
				pj("properties", "properties", true, "JSON object of resource properties to change"),
			},
		},
		{
			Domain: "resource", Name: "curve-set-points", PluginCommand: "curve_set_points",
			Summary: "Set the points of a Curve resource",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				pj("points", "points", true, `JSON array of {"x":..,"y":..} points`),
				ps("path", "path", false, "", "Node path when targeting an assigned curve"),
				ps("property", "property", false, "", "Property when targeting an assigned curve"),
				ps("resource-path", "resource_path", false, "", "res:// path of a Curve resource"),
			},
		},
		{
			Domain: "resource", Name: "environment-create", PluginCommand: "environment_create",
			Summary: "Create an Environment resource from a preset",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", false, "", "Node path when assigning"),
				ps("preset", "preset", false, "default", "Environment preset name"),
				pj("properties", "properties", false, "JSON object overriding preset properties"),
				pj("sky", "sky", false, "Sky settings (JSON)"),
				ps("resource-path", "resource_path", false, "", "res:// path to save to"),
				pb("overwrite", "overwrite", false, "false", "Replace an existing file"),
			},
		},
		{
			Domain: "resource", Name: "physics-shape-autofit", PluginCommand: "physics_shape_autofit",
			Summary: "Auto-fit a collision shape to a node's geometry",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "Scene path of the CollisionShape node"),
				ps("source-path", "source_path", false, "", "Geometry source node path (default: sibling mesh)"),
				ps("shape-type", "shape_type", false, "", "Force a shape type (default: auto)"),
			},
		},
		{
			// 上游 v4 原生命令：批量为 MeshInstance3D 生成碰撞体（StaticBody3D/Area3D
			// + 形状子节点），插件侧 30s deferred 预算 → ScanTimeout。
			Domain: "resource", Name: "physics-shape-generate", PluginCommand: "physics_shape_generate",
			Summary: "Batch-generate collision bodies+shapes for MeshInstance3D nodes",
			Timeout: ScanTimeout, Write: true,
			Params: []ParamSpec{
				pj("paths", "paths", true, `JSON array of MeshInstance3D scene paths, e.g. ["Root/MeshA"] (max 1024)`),
				ps("shape-type", "shape_type", false, "box", "box | sphere | capsule | cylinder"),
				ps("body-type", "body_type", false, "static", "static | area"),
				ps("scene-file", "scene_file", false, "", "Scene file to edit (default: currently edited scene)"),
				pb("overwrite", "overwrite", false, "false", "Refresh colliders that already carry generated provenance (undoable)"),
			},
		},
		{
			Domain: "resource", Name: "gradient-texture-create", PluginCommand: "gradient_texture_create",
			Summary: "Create a GradientTexture2D resource",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				pj("stops", "stops", true, `JSON array of {"offset":..,"color":..} stops`),
				pi("width", "width", false, "256", "Texture width"),
				pi("height", "height", false, "1", "Texture height"),
				ps("fill", "fill", false, "linear", "linear | radial"),
				ps("path", "path", false, "", "Node path when assigning"),
				ps("property", "property", false, "", "Property when assigning"),
				ps("resource-path", "resource_path", false, "", "res:// path to save to"),
				pb("overwrite", "overwrite", false, "false", "Replace an existing file"),
			},
		},
		{
			Domain: "resource", Name: "noise-texture-create", PluginCommand: "noise_texture_create",
			Summary: "Create a NoiseTexture2D resource",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("noise-type", "noise_type", false, "simplex_smooth", "simplex | simplex_smooth | cellular | perlin | value_cubic"),
				pi("width", "width", false, "512", "Texture width"),
				pi("height", "height", false, "512", "Texture height"),
				pf("frequency", "frequency", false, "0.01", "Noise frequency"),
				pi("seed", "seed", false, "0", "Random seed (0 = random)"),
				pi("fractal-octaves", "fractal_octaves", false, "0", "Fractal octaves (0 = default)"),
				ps("path", "path", false, "", "Node path when assigning"),
				ps("property", "property", false, "", "Property when assigning"),
				ps("resource-path", "resource_path", false, "", "res:// path to save to"),
				pb("overwrite", "overwrite", false, "false", "Replace an existing file"),
			},
		},
		{
			Domain: "resource", Name: "spriteframes-add-animation", PluginCommand: "spriteframes_add_animation",
			Summary: "Add a named animation to a SpriteFrames .tres",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("resource-path", "resource_path", true, "", "res:// path of the SpriteFrames .tres"),
				ps("name", "name", true, "", "Animation name"),
				pf("speed", "speed", false, "5.0", "Animation speed in FPS"),
				pb("loop", "loop", false, "true", "Whether the animation loops"),
			},
		},
		{
			Domain: "resource", Name: "spriteframes-add-frame", PluginCommand: "spriteframes_add_frame",
			Summary: "Append a frame (whole texture or an atlas region) to a SpriteFrames animation",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("resource-path", "resource_path", true, "", "res:// path of the SpriteFrames .tres"),
				ps("anim", "anim", true, "", "Target animation name"),
				ps("texture", "texture", true, "", "res:// path of the frame texture"),
				ps("region", "region", false, "", `Atlas region as "x,y,w,h" (builds an AtlasTexture frame; omit for the whole texture)`),
				pi("at-index", "at_index", false, "", "Insert position (default: append)"),
			},
		},
		{
			Domain: "resource", Name: "spriteframes-from-sheet", PluginCommand: "spriteframes_from_sheet",
			Summary: "Batch-build SpriteFrames animations from a sprite sheet grid",
			Timeout: DefaultTimeout, Write: true,
			DocNote: `Animations named in --rows are rebuilt in place (idempotent); others are untouched. Example: ` + "`resource spriteframes-from-sheet --resource-path res://assets/hero.tres --texture res://assets/hero.png --cell 32x32 --rows \"0:normal_down,1:normal_left\" --fps 8`.",
			Params: []ParamSpec{
				ps("resource-path", "resource_path", true, "", "res:// path of the SpriteFrames .tres (created if missing)"),
				ps("texture", "texture", true, "", "res:// path of the sprite sheet texture"),
				ps("cell", "cell", true, "", `Cell size as "WxH", e.g. 32x32`),
				ps("rows", "rows", true, "", `Row-to-animation map, e.g. "0:idle,1:walk"`),
				pf("fps", "fps", false, "8.0", "Animation speed (FPS) for every generated animation"),
				pb("loop", "loop", false, "true", "Whether the generated animations loop"),
			},
		},
		{
			Domain: "resource", Name: "spriteframes-list-frames", PluginCommand: "resource_spriteframes_list_frames",
			Summary:      "List the frames of a SpriteFrames .tres",
			Timeout:      DefaultTimeout,
			ResponseNote: `{"animations"}`,
			Params: []ParamSpec{
				ps("resource", "resource", true, "", "res:// path of the SpriteFrames .tres"),
				ps("animation", "animation", false, "", "Only this animation (default: all)"),
			},
		},
		{
			Domain: "resource", Name: "spriteframes-swap-frames", PluginCommand: "resource_spriteframes_swap_frames",
			Summary: "Swap the frame lists of two animations in a SpriteFrames .tres",
			Timeout: DefaultTimeout, Write: true,
			ResponseNote: `{"swapped","frame_counts"}`,
			Params: []ParamSpec{
				ps("resource", "resource", true, "", "res:// path of the SpriteFrames .tres"),
				ps("animation-a", "animation_a", true, "", "First animation name"),
				ps("animation-b", "animation_b", true, "", "Second animation name"),
			},
		},
		{
			// 上游 v4.6.2 新增：跨帧准备 MultiMesh 实例缓冲（deferred 30s，客户端 32s）。
			Domain: "resource", Name: "multimesh-set-instances", PluginCommand: "multimesh_set_instances",
			Summary: "Set instances of a MultiMeshInstance3D's MultiMesh from bulk rows (up to 4096)",
			Timeout: BulkBakeTimeout, Write: true,
			ResponseNote: `{"path","instance_count","use_colors","use_custom_data","changed","undoable"}` +
				` — deferred reply after the cross-frame buffer build commits. instance_count is len(instances); use_colors/use_custom_data are the flags of the new MultiMesh; changed reports whether any buffer/setting actually differed (undoable equals changed; false when an identical buffer is rewritten).`,
			DocNote: "Replaces the target `MultiMeshInstance3D.multimesh` with a freshly built `TRANSFORM_3D` MultiMesh from `--instances` rows, built across editor frames (4ms frame budget) under a 30s plugin deferred budget (`BulkBakeTimeout` 32s on the CLI, matching upstream `MULTIMESH_TIMEOUT_SEC=32`). " +
				"`instances` is a JSON array of 0..4096 rows (`MAX_INSTANCES=4096`; >4096 → `VALUE_OUT_OF_RANGE`). Each row is an object where `transform` is REQUIRED and ONLY the keys `transform`, `color`, `custom_data` are allowed (any other key fails `INVALID_PARAMS` with `error.data.row` and `error.data.field`). " +
				"`transform` shapes (via `parse_transform3d`): `{\"position\":[x,y,z],\"rotation_degrees\":[rx,ry,rz],\"scale\":[sx,sy,sz]}` (position accepts {\"x\":..,\"y\":..,\"z\":..} too; `rotation` in radians is an alternative to `rotation_degrees`), OR `{\"basis\":...,\"origin\":[x,y,z]}` — must be finite and fit float32. " +
				"`color` accepts `\"#rrggbb\"`/color string, `{\"r\":..,\"g\":..,\"b\":..,\"a\"?:..}`, `[r,g,b]` or `[r,g,b,a]`; `custom_data` must be exactly 4 finite numbers `[r,g,b,a]` (raw shader floats, NOT normalized to 0..1). " +
				"Channel rules (automatic from row keys, scanned across ALL rows): `use_colors` is set true iff AT LEAST ONE row has a `color` key, and `use_custom_data` true iff AT LEAST ONE row has a `custom_data` key. Rows missing a channel that is enabled get default white `(1,1,1,1)` for `color` or zero `(0,0,0,0)` for `custom_data`. Because the candidate MultiMesh is new, omitting `color` on every row turns `use_colors` back to false even if the old MultiMesh had it enabled. " +
				"Mesh source: `--mesh-path` (`res://` Mesh file) and `--mesh-node-path` (`MeshInstance3D` node path to copy its mesh from) are mutually exclusive (both non-empty → `INVALID_PARAMS`); omit both to keep the existing MultiMesh's mesh. If the resulting mesh is null while `instances` is non-empty, fails `MISSING_REQUIRED_PARAM`. Empty `instances:[]` is allowed and clears instances. " +
				"Existing MultiMesh constraints: `instance_count` must be ≤ 4096, scripted MultiMeshes are refused (`WRONG_TYPE`, editing would discard the script), and a populated 2D MultiMesh (`TRANSFORM_2D` with instances) is refused. Preserves `custom_aabb`, `physics_interpolation_quality`, `visible_instance_count` (clamped to count; reset to -1 when count becomes 0), `resource_name`, `resource_local_to_scene` and metadata. " +
				"`scene_file` is an expected edited-scene guard (`EDITED_SCENE_MISMATCH` if non-empty and != active `scene_file_path`); target must be scene-owned/writable; refuses `playing`/`importing` and any scene/tab switch or concurrent edit during the job (`EDITED_SCENE_MISMATCH`). " +
				"`batch execute` CANNOT run `multimesh_set_instances` (in `FORBIDDEN_SUBCOMMANDS` because buffer preparation spans frames and its deferred reply has no completion channel inside a batch) — call `resource multimesh-set-instances` directly.",
			Params: []ParamSpec{
				ps("path", "path", true, "", "Scene path of the target MultiMeshInstance3D"),
				pj("instances", "instances", true, `JSON array of 0..4096 instance rows (MAX_INSTANCES=4096): [{"transform":{"position":[x,y,z],"rotation_degrees":[rx,ry,rz],"scale":[sx,sy,sz]} (or {"basis":...,"origin":...}), "color":"#rrggbb" | {"r":..,"g":..,"b":..,"a":..} | [r,g,b] | [r,g,b,a], "custom_data":[r,g,b,a]}] (transform required per row; only transform/color/custom_data keys allowed)`),
				ps("mesh-path", "mesh_path", false, "", "Optional res:// Mesh resource path to set (mutually exclusive with --mesh-node-path)"),
				ps("mesh-node-path", "mesh_node_path", false, "", "Optional MeshInstance3D node path to copy mesh from (mutually exclusive with --mesh-path)"),
				ps("scene-file", "scene_file", false, "", "Optional expected edited-scene file guard (must match active scene's scene_file_path or fail EDITED_SCENE_MISMATCH)"),
			},
		},
		{
			// 上游 v4.6.2 新增：读取 MeshInstance3D 的 ArrayMesh surface format 位与通道（只读分页）。
			Domain: "resource", Name: "mesh-surface-formats", PluginCommand: "mesh_surface_formats",
			Summary: "Inspect ArrayMesh surface format bitmasks and enabled vertex channels",
			Timeout: DefaultTimeout, Write: false,
			ResponseNote: `{"node_path","surface_count","surfaces":[{"index","primitive","format","channels"}],"next_offset"}` +
				` — surface_count is the total number of surfaces; surfaces holds the requested page with format bitmask and channels (names from vertex, normal, tangent, color, uv, uv2, custom0..custom3, bones, weights, index whose format bit is set); next_offset is the next page offset or null on the last page.`,
			DocNote: "`node_path` must resolve to a node inside the edited scene (`McpScenePath.from_node` non-empty — nodes outside the scene root are rejected `NODE_NOT_FOUND`) that is a `MeshInstance3D` with an `ArrayMesh` (`WRONG_TYPE` otherwise). " +
				"`scene_file` is an optional expected-scene guard (must match the edited scene's `scene_file_path` or fails `EDITED_SCENE_MISMATCH`). " +
				"`offset` must be ≥ 0 (default 0, omitted from the wire unless explicitly set via flag or `--params`) and `limit` must be 1..32 (default 16, sent at default; plugin default is also 16); non-whole values fail `WRONG_TYPE`, out-of-range values fail `VALUE_OUT_OF_RANGE`.",
			Params: []ParamSpec{
				ps("node-path", "node_path", true, "", "Scene path of the MeshInstance3D (must own an ArrayMesh) inside the edited scene"),
				ps("scene-file", "scene_file", false, "", "Optional expected edited-scene file guard"),
				pi("offset", "offset", false, "0", "Surface pagination offset (>= 0)"),
				pi("limit", "limit", false, "16", "Surfaces per page (1..32, default 16)"),
			},
		},
	}
}

// apiOps: ClassDB metadata.
func apiOps() []OpSpec {
	return []OpSpec{
		{
			Domain: "api", Name: "get-class", PluginCommand: "get_class_info",
			Summary: "Inspect ClassDB metadata for a Godot class (default: properties only)",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("class-name", "class_name", true, "", "Class name, e.g. Node3D"),
				pj("sections", "sections", false, `JSON array of sections (properties, methods, signals, enums, constants, inheritors) or "all"`),
				pb("include-inherited", "include_inherited", false, "false", "Include inherited members"),
				pb("include-inheritors", "include_inheritors", false, "false", "Include the inheritors section"),
				pi("offset", "offset", false, "0", "Pagination offset (one section at a time)"),
				pi("limit", "limit", false, "100", "Pagination limit (0 = all)"),
			},
		},
	}
}
