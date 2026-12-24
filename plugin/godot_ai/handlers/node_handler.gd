@tool
extends "res://addons/godot_ai/handlers/command_handler.gd"

const ErrorCodes := preload("res://addons/godot_ai/utils/error_codes.gd")
const ScenePlacement := preload("res://addons/godot_ai/handlers/scene_instance_placement.gd")
const VariantSerializer := preload("res://addons/godot_ai/utils/variant_serializer.gd")

## Handles node creation and manipulation with undo/redo support.

const ResourceHandler := preload("res://addons/godot_ai/handlers/resource_handler.gd")
const MAX_PACKED_BYTE_ARRAY_SIZE := 65536

var _undo_redo: EditorUndoRedoManager


func _init(undo_redo: EditorUndoRedoManager) -> void:
	_undo_redo = undo_redo


func set_editable_children(params: Dictionary) -> Dictionary:
	if not params.has("editable"):
		return ErrorCodes.make(ErrorCodes.MISSING_REQUIRED_PARAM, "Missing required param: editable")
	if not params.editable is bool:
		return ErrorCodes.make(ErrorCodes.WRONG_TYPE, "editable must be a boolean")
	var resolved := McpNodeValidator.resolve_or_error(params.get("path", ""), "path", params.get("scene_file", ""), true)
	if resolved.has("error"):
		return resolved
	var node: Node = resolved.node
	var root: Node = resolved.scene_root
	if node == root or node.scene_file_path.is_empty():
		return ErrorCodes.make(ErrorCodes.INVALID_PARAMS, "Editable Children requires an instanced scene root beneath the active scene root: %s" % resolved.path)
	var previous := root.is_editable_instance(node)
	var editable: bool = params.editable
	var changed := previous != editable
	if changed and not editable:
		var disable_error := _editable_children_disable_error(node, root)
		if not disable_error.is_empty():
			return disable_error
	if changed:
		_undo_redo.create_action("MCP: Set Editable Children on %s" % node.name)
		_undo_redo.add_do_method(root, "set_editable_instance", node, editable)
		_undo_redo.add_undo_method(root, "set_editable_instance", node, previous)
		_undo_redo.commit_action()
	return {"data": {"path": resolved.path, "editable": root.is_editable_instance(node), "previous_editable": previous, "changed": changed, "undoable": changed}}


## Disabling makes PackedScene skip source-owned children and their subtrees.
## Inspect the saved overrides without temporarily changing the live flag.
static func _editable_children_disable_error(instance: Node, root: Node) -> Dictionary:
	var packed := PackedScene.new()
	var err := packed.pack(root)
	if err != OK:
		return ErrorCodes.make(ErrorCodes.INTERNAL_ERROR, "Cannot inspect scene overrides before disabling Editable Children: %s" % error_string(err))
	var state := packed.get_state()
	for i in state.get_node_count():
		var node := root.get_node_or_null(state.get_node_path(i))
		if _depends_on_editable_instance(node, instance):
			return _editable_children_has_edits(node, root)
	for i in state.get_connection_count():
		var source := root.get_node_or_null(state.get_connection_source(i))
		if _depends_on_editable_instance(source, instance):
			return _editable_children_has_edits(source, root)
	var pending: Array[Node] = [instance]
	while not pending.is_empty():
		var parent: Node = pending.pop_back()
		for child in parent.get_children():
			if root.is_editable_instance(child) and _depends_on_editable_instance(child, instance):
				return _editable_children_has_edits(child, root)
			pending.append(child)
	return {}


static func _depends_on_editable_instance(node: Node, instance: Node) -> bool:
	var current := node
	while current != null and current != instance:
		if current.owner == instance:
			return true
		current = current.get_parent()
	return false


static func _editable_children_has_edits(node: Node, root: Node) -> Dictionary:
	return ErrorCodes.make(ErrorCodes.INVALID_PARAMS, "Cannot disable Editable Children: %s has saved child overrides, attachments, signals, or nested Editable Children that would be lost. Revert those edits or disable nested instances first; this operation never discards them." % McpScenePath.from_node(node, root))


func create_node(params: Dictionary) -> Dictionary:
	var node_type: String = params.get("type", "")
	var node_name: String = params.get("name", "")
	var scene_path: String = params.get("scene_path", "")
	var resolved := _resolve_creation_parent(params)
	if resolved.has("error"):
		return resolved
	var scene_root: Node = resolved.root
	var parent: Node = resolved.parent

	var new_node: Node

	if not scene_path.is_empty():
		# Scene instancing path — load and instantiate a PackedScene.
		# GEN_EDIT_STATE_INSTANCE makes the editor treat the result as a real
		# scene instance (foldout icon, the .tscn stores a reference instead of
		# an exploded subtree). Descendants remain owned by their sub-scene;
		# setting their owner to our scene_root would break the instance link.
		var scene_path_err = McpPathValidator.loadable_error(scene_path, "scene_path")
		if scene_path_err != null:
			return scene_path_err
		if not ResourceLoader.exists(scene_path):
			return ErrorCodes.make(ErrorCodes.RESOURCE_NOT_FOUND, "Scene not found: %s" % scene_path)
		var packed_scene = ResourceLoader.load(scene_path)
		if packed_scene == null or not packed_scene is PackedScene:
			return ErrorCodes.make(ErrorCodes.WRONG_TYPE, "Resource at %s is not a PackedScene" % scene_path)
		new_node = packed_scene.instantiate(PackedScene.GEN_EDIT_STATE_INSTANCE)
		if new_node == null:
			return ErrorCodes.make(ErrorCodes.INTERNAL_ERROR, "Failed to instantiate scene: %s" % scene_path)
	else:
		# ClassDB path — create by type.
		if node_type.is_empty():
			return ErrorCodes.make(ErrorCodes.MISSING_REQUIRED_PARAM, "Missing required param: type (or provide scene_path)")
		if not ClassDB.class_exists(node_type):
			return ErrorCodes.make(ErrorCodes.VALUE_OUT_OF_RANGE, "Unknown node type: %s" % node_type)
		if not ClassDB.is_parent_class(node_type, "Node"):
			return ErrorCodes.make(ErrorCodes.WRONG_TYPE, "%s is not a Node type" % node_type)
		new_node = ClassDB.instantiate(node_type)
		if new_node == null:
			return ErrorCodes.make(ErrorCodes.INTERNAL_ERROR, "Failed to instantiate %s" % node_type)

	if not node_name.is_empty():
		new_node.name = node_name

	_undo_redo.create_action("MCP: Create %s" % new_node.name)
	_undo_redo.add_do_method(parent, "add_child", new_node, true)
	_undo_redo.add_do_method(new_node, "set_owner", scene_root)
	_undo_redo.add_do_reference(new_node)
	_undo_redo.add_undo_method(parent, "remove_child", new_node)
	_undo_redo.commit_action()

	var response := {
		"name": new_node.name,
		"type": new_node.get_class(),
		"path": McpScenePath.from_node(new_node, scene_root),
		"parent_path": McpScenePath.from_node(parent, scene_root),
		"undoable": true,
	}
	if not scene_path.is_empty():
		response["scene_path"] = scene_path
	return {"data": response}


func instantiate_scene(params: Dictionary) -> Dictionary:
	for field in ["scene_path", "parent_path", "name", "scene_file", "space"]:
		if params.has(field) and not params[field] is String:
			return ErrorCodes.make(ErrorCodes.WRONG_TYPE, "%s must be a string" % field)
	var scene_path: String = params.get("scene_path", "")
	var path_error: Variant = McpPathValidator.path_error(scene_path, "scene_path")
	if path_error != null:
		return path_error
	scene_path = scene_path.replace("\\", "/").simplify_path()
	if scene_path.get_extension().to_lower() != "tscn":
		return ErrorCodes.make(ErrorCodes.VALUE_OUT_OF_RANGE, "scene_path must name a saved res:// .tscn scene")
	var space: String = params.get("space", "local")
	if space not in ["local", "world"]:
		return ErrorCodes.make(ErrorCodes.VALUE_OUT_OF_RANGE, "space must be local or world")
	var placement := ScenePlacement.parse_fields(params)
	if placement.has("error"):
		return placement
	var resolved := _resolve_instance_parent(params)
	if resolved.has("error"):
		return resolved
	if not FileAccess.file_exists(scene_path):
		return ErrorCodes.make(ErrorCodes.RESOURCE_NOT_FOUND, "Saved scene not found: %s" % scene_path)
	var loaded := ScenePlacement.load_checked(scene_path, resolved.root.scene_file_path)
	if loaded.has("error"):
		return loaded
	return _place_instance(loaded.scene, scene_path, params, placement.fields, resolved)


static func _resolve_instance_parent(params: Dictionary) -> Dictionary:
	var resolved := _resolve_creation_parent(params)
	if resolved.has("error"):
		return resolved
	var parent: Node = resolved.parent
	var root: Node = resolved.root
	if parent != root and not root.is_ancestor_of(parent):
		return ErrorCodes.make(ErrorCodes.NODE_NOT_FOUND, "parent_path must resolve inside the edited scene")
	var ancestor := parent
	while ancestor != root:
		if ancestor.owner == null:
			return ErrorCodes.make(ErrorCodes.VALUE_OUT_OF_RANGE, "parent_path passes through '%s', which is not owned by a saved scene" % ancestor.name)
		ancestor = ancestor.get_parent()
	return resolved


func _place_instance(packed_scene: PackedScene, scene_path: String, params: Dictionary, fields: Dictionary, resolved: Dictionary) -> Dictionary:
	var instance := _instantiate_packed_scene(packed_scene, scene_path)
	if instance.has("error"):
		return instance
	var new_node: Node = instance.node
	var placement := ScenePlacement.resolve_transform(new_node, resolved.parent, params.get("space", "local"), fields)
	if placement.has("error"):
		new_node.free()
		return placement
	return _commit_placed_scene(new_node, params.get("name", ""), scene_path, resolved, placement.get("properties", {}))


static func _resolve_creation_parent(params: Dictionary) -> Dictionary:
	var scene_check := McpScenePath.require_edited_scene(params.get("scene_file", ""))
	if scene_check.has("error"):
		return scene_check
	var scene_root: Node = scene_check.node
	var parent_path: String = params.get("parent_path", "")
	var parent := scene_root
	if not parent_path.is_empty():
		parent = McpScenePath.resolve(parent_path, scene_root)
		if parent == null:
			return ErrorCodes.make(ErrorCodes.NODE_NOT_FOUND, McpScenePath.format_parent_error(parent_path, scene_root))
	var write_error := McpNodeValidator.writable_error(parent, scene_root)
	if not write_error.is_empty():
		return write_error
	return {"parent": parent, "root": scene_root}


static func _instantiate_packed_scene(packed_scene: PackedScene, scene_path: String) -> Dictionary:
	# The root retains its scene link. Its descendants retain their source owners.
	var new_node := packed_scene.instantiate(PackedScene.GEN_EDIT_STATE_INSTANCE)
	if new_node == null:
		return ErrorCodes.make(ErrorCodes.INTERNAL_ERROR, "Failed to instantiate scene: %s" % scene_path)
	return {"node": new_node}


func _commit_placed_scene(new_node: Node, node_name: String, scene_path: String, resolved: Dictionary, properties: Dictionary) -> Dictionary:
	if not node_name.is_empty():
		new_node.name = node_name

	var parent: Node = resolved.parent
	var scene_root: Node = resolved.root
	_undo_redo.create_action("MCP: Create %s" % new_node.name, UndoRedo.MERGE_DISABLE, scene_root)
	for property: StringName in properties:
		# Set detached properties without recording editor overrides on a path
		# that does not exist until the subsequent attachment.
		_undo_redo.add_do_method(new_node, &"set", property, properties[property])
	_undo_redo.add_do_method(parent, "add_child", new_node, true)
	_undo_redo.add_do_method(new_node, "set_owner", scene_root)
	_undo_redo.add_do_reference(new_node)
	_undo_redo.add_undo_method(parent, "remove_child", new_node)
	_undo_redo.commit_action()

	var response := {
		"name": new_node.name,
		"type": new_node.get_class(),
		"path": McpScenePath.from_node(new_node, scene_root),
		"parent_path": McpScenePath.from_node(parent, scene_root),
		"undoable": true,
	}
	if not scene_path.is_empty():
		response["scene_path"] = scene_path
	return {"data": response}


func delete_node(params: Dictionary) -> Dictionary:
	var resolved := _resolve_node(params, true)
	if resolved.has("error"):
		return resolved
	var node: Node = resolved.node
	var node_path: String = resolved.path
	var scene_root: Node = resolved.scene_root
	var structure_error := McpNodeValidator.structure_error(node, scene_root)
	if not structure_error.is_empty():
		return structure_error

	# godot-ai-cli fork patch: Variant 显式标注（demo 工程把 INFERRED_DECLARATION 视为错误）。
	var root_err: Variant = _reject_if_scene_root(node, scene_root, "delete")
	if root_err != null:
		return root_err

	var parent := node.get_parent()
	var idx := node.get_index()

	_undo_redo.create_action("MCP: Delete %s" % node.name)
	_undo_redo.add_do_method(parent, "remove_child", node)
	_undo_redo.add_undo_method(parent, "add_child", node, true)
	_undo_redo.add_undo_method(parent, "move_child", node, idx)
	## Godot clears owners outside the detached subtree. Restore them after
	## reattaching it so its scene-owned descendants are saved again.
	var pending: Array[Node] = [node]
	while not pending.is_empty():
		var descendant: Node = pending.pop_back()
		var owner := descendant.owner
		if owner != null and owner != node and not node.is_ancestor_of(owner):
			_undo_redo.add_undo_method(descendant, "set_owner", owner)
		pending.append_array(descendant.get_children(true))
	_undo_redo.add_undo_reference(node)
	_undo_redo.commit_action()

	return {
		"data": {
			"path": node_path,
			"undoable": true,
		}
	}


func reparent_node(params: Dictionary) -> Dictionary:
	var resolved := _resolve_node(params, true)
	if resolved.has("error"):
		return resolved
	var node: Node = resolved.node
	var node_path: String = resolved.path
	var scene_root: Node = resolved.scene_root
	var structure_error := McpNodeValidator.structure_error(node, scene_root)
	if not structure_error.is_empty():
		return structure_error

	var new_parent_path: String = params.get("new_parent", "")
	if new_parent_path.is_empty():
		return ErrorCodes.make(ErrorCodes.MISSING_REQUIRED_PARAM, "Missing required param: new_parent")

	var new_parent := McpScenePath.resolve(new_parent_path, scene_root)
	if new_parent == null:
		return ErrorCodes.make(ErrorCodes.NODE_NOT_FOUND, McpScenePath.format_parent_error(new_parent_path, scene_root))

	# godot-ai-cli fork patch: Variant 显式标注（demo 工程把 INFERRED_DECLARATION 视为错误）。
	var root_err: Variant = _reject_if_scene_root(node, scene_root, "reparent")
	if root_err != null:
		return root_err

	var write_error := McpNodeValidator.writable_error(new_parent, scene_root)
	if not write_error.is_empty():
		return write_error

	# Prevent reparenting a node to itself or to one of its own descendants.
	# Godot's `A.is_ancestor_of(B)` returns true iff B is a descendant of A, so
	# the direction here matters: we want `node.is_ancestor_of(new_parent)` to
	# catch "new_parent is below node in the tree" and thus would create a
	# cycle. The previous direction (`new_parent.is_ancestor_of(node)`) asked
	# the opposite question — whether we were trying to move a node to one of
	# its own ancestors — which is a perfectly valid operation. See issue #121.
	if node == new_parent or node.is_ancestor_of(new_parent):
		return ErrorCodes.make(ErrorCodes.INVALID_PARAMS, "Cannot reparent a node to itself or its descendant")

	var old_parent := node.get_parent()
	var old_idx := node.get_index()
	## Ported from upstream PR #927 at
	## 1a95bcca51d81d29de925c2f636814eaa037c1c2 (issue #904). Snapshot
	## descendants before commit: remove_child clears owner on any child whose
	## owner sits outside the pruned subtree, so both do and undo must restore
	## those owners as part of the recorded action.
	var descendants := _collect_descendants(node)

	_undo_redo.create_action("MCP: Reparent %s" % node.name)
	_undo_redo.add_do_method(old_parent, "remove_child", node)
	_undo_redo.add_do_method(new_parent, "add_child", node, true)
	_undo_redo.add_do_method(node, "set_owner", scene_root)
	for child in descendants:
		## Preserve intentional null owners and owners that live inside the
		## moved subtree. `remove_child` clears owners outside the subtree, so
		## only those need to be re-normalized to scene_root. The subtree is
		## still intact here because the recorded do-methods have not run yet.
		##
		## Re-owning an instance's internal nodes with scene_root flattened the
		## sub-scene on save and dropped its overrides (#1118).
		var prior_owner: Node = child.owner
		if prior_owner == null or prior_owner == node or node.is_ancestor_of(prior_owner):
			continue
		_undo_redo.add_do_method(child, "set_owner", scene_root)
	_undo_redo.add_do_reference(node)
	_undo_redo.add_undo_method(new_parent, "remove_child", node)
	_undo_redo.add_undo_method(old_parent, "add_child", node, true)
	_undo_redo.add_undo_method(old_parent, "move_child", node, old_idx)
	_undo_redo.add_undo_method(node, "set_owner", scene_root)
	for child in descendants:
		## Keep a null owner as null. Substituting scene_root would make an
		## intentionally unowned descendant scene-owned on undo (#904).
		var prior_owner: Node = child.owner
		_undo_redo.add_undo_method(child, "set_owner", prior_owner)
	_undo_redo.add_undo_reference(node)
	_undo_redo.commit_action()

	return {
		"data": {
			"path": McpScenePath.from_node(node, scene_root),
			"old_parent": McpScenePath.from_node(old_parent, scene_root),
			"new_parent": McpScenePath.from_node(new_parent, scene_root),
			"undoable": true,
		}
	}


func set_property(params: Dictionary) -> Dictionary:
	var resolved := _resolve_node(params, true)
	if resolved.has("error"):
		return resolved
	var node: Node = resolved.node
	var node_path: String = resolved.path
	var scene_root: Node = resolved.scene_root

	var property: String = params.get("property", "")
	if property.is_empty():
		return ErrorCodes.make(ErrorCodes.MISSING_REQUIRED_PARAM, "Missing required param: property")
	if property == "name":
		var structure_error := McpNodeValidator.structure_error(node, scene_root)
		if not structure_error.is_empty():
			return structure_error

	if not "value" in params:
		return ErrorCodes.make(ErrorCodes.MISSING_REQUIRED_PARAM, "Missing required param: value")

	var value = params.get("value")

	var found := false
	var prop_type: int = TYPE_NIL
	var prop_usage: int = PROPERTY_USAGE_DEFAULT
	# godot-ai-cli fork patch: $node 引用赋值需要 hint 信息判定槽位期望类型。
	var prop_hint: int = PROPERTY_HINT_NONE
	var prop_hint_string: String = ""
	for prop in node.get_property_list():
		if prop.name == property:
			found = true
			prop_type = prop.get("type", TYPE_NIL)
			prop_usage = int(prop.get("usage", PROPERTY_USAGE_DEFAULT))
			prop_hint = prop.get("hint", PROPERTY_HINT_NONE)
			prop_hint_string = prop.get("hint_string", "")
			break
	if not found:
		return ErrorCodes.make(ErrorCodes.PROPERTY_NOT_ON_CLASS, McpPropertyErrors.build_message(node, property))

	var old_value = node.get(property)
	# Prefer declared property type; fall back to runtime type for dynamic props
	# (scripted @export vars can report TYPE_NIL in the property list).
	var target_type: int = prop_type if prop_type != TYPE_NIL else typeof(old_value)

	var instantiated_resource := false

	# Some MCP clients (Cline) stringify the documented {"__class__": "BoxMesh", ...}
	# value before sending. Promote that string back to a Dictionary here so the
	# `__class__` branch below handles it, instead of the next branch treating
	# the JSON blob as a res:// path and emitting "Resource not found: {...}".
	# See #206.
	if target_type == TYPE_OBJECT and value is String and value.begins_with("{"):
		var json := JSON.new()
		if json.parse(value) == OK and json.data is Dictionary and (json.data as Dictionary).has("__class__"):
			value = json.data

	# godot-ai-cli fork patch: {"$node": "../Sprite2D"} 编码——节点引用赋值分支
	# （@export var target: CanvasItem 这类 Node 派生对象槽）。必须先于资源路径
	# 与 __class__ 分支处理——Dictionary 值不会进资源分支，但混用 __class__
	# 等其他键时必须在这里明确报错，而不是落入通用 coercion。
	if value is Dictionary and (value as Dictionary).has("$node"):
		return _set_node_reference(
			node, node_path, property, target_type, prop_hint, prop_hint_string, value, old_value
		)

	var nil_resource_string: bool = target_type == TYPE_NIL and (value == "" or (value is String and value.begins_with("res://")))
	var resource_string_value: bool = value is String and (target_type == TYPE_OBJECT or nil_resource_string)
	## Node-typed exports (`@export var target: Control`) are TYPE_OBJECT with
	## PROPERTY_HINT_NODE_TYPE, so a string here is a node path, not a
	## resource path (#1144): a leading "/" is a clean scene path like `path`;
	## anything else is relative to the node, which is how the Inspector
	## stores the reference. "" still clears through the branch below.
	var node_typed_path: bool = (
		target_type == TYPE_OBJECT
		and prop_hint == PROPERTY_HINT_NODE_TYPE
		and value is String
		and not (value as String).is_empty()
	)
	if node_typed_path:
		var resolved_target: Variant = _resolve_node_reference(value, node, scene_root, node_path, "value")
		if resolved_target is Dictionary:
			return resolved_target
		var target: Node = resolved_target
		if not _node_matches_hint(target, prop_hint_string):
			return ErrorCodes.make(
				ErrorCodes.WRONG_TYPE,
				"value: %s is a %s, which is not a %s" % [
					value, _object_type_label(target.get_class(), target.get_script()), prop_hint_string,
				],
			)
		value = target
	elif resource_string_value:
		if value == "":
			value = null
		else:
			var value_path_err = McpPathValidator.loadable_error(value, "value")
			if value_path_err != null:
				return value_path_err
			if not ResourceLoader.exists(value):
				return ErrorCodes.make(ErrorCodes.RESOURCE_NOT_FOUND, "Resource not found: %s" % value)
			var loaded := ResourceLoader.load(value)
			if loaded == null:
				return ErrorCodes.make(ErrorCodes.RESOURCE_NOT_FOUND, "Resource not found: %s" % value)
			value = loaded
	elif target_type == TYPE_OBJECT and value is Dictionary and value.has("__class__"):
		# Shortcut: {"__class__": "BoxMesh", "size": {...}} instantiates a
		# fresh Resource subclass and applies the remaining keys as
		# properties. Mirrors resource_create's inline-assign path but
		# avoids a separate tool call for the common case.
		var type_str: String = value.get("__class__", "")
		# godot-ai-cli fork patch: Variant 显式标注（demo 工程把 INFERRED_DECLARATION 视为错误）。
		var made: Variant = ResourceHandler._instantiate_resource(type_str)
		if made is Dictionary:
			return made
		var res: Resource = made
		var remaining: Dictionary = (value as Dictionary).duplicate()
		remaining.erase("__class__")
		if not remaining.is_empty():
			# godot-ai-cli fork patch: Variant 显式标注（demo 工程把 INFERRED_DECLARATION 视为错误）。
			var apply_err: Variant = ResourceHandler._apply_resource_properties(res, remaining)
			if apply_err != null:
				return apply_err
		value = res
		instantiated_resource = true
	elif target_type == TYPE_ARRAY and old_value is Array and (old_value as Array).is_typed():
		## Typed Array[T] slot (#612): the generic TYPE_ARRAY passthrough
		## hands an untyped Array to Godot's typed setter, which rejects it
		## wholesale and leaves the slot at its default — with success still
		## reported. Route through the element-aware coercer instead; errors
		## name the offending element index.
		var typed_out: Variant = _coerce_typed_array(value, old_value, "", node, scene_root, node_path)
		if typed_out is Dictionary:
			return typed_out
		value = typed_out
	elif (
		target_type == TYPE_DICTIONARY
		and old_value is Dictionary
		and (old_value as Dictionary).is_typed()
	):
		## Typed Dictionary[K, V] slot (#612 stage 3) — same silent-drop
		## family as typed arrays. A successful result is always a TYPED
		## Dictionary (a cleared duplicate of the slot), while the error
		## envelope is an untyped {"error": ...} — that's the discriminator
		## (a legit payload could contain an "error" key; typedness can't lie).
		var typed_dict_out: Dictionary = _coerce_typed_dictionary(value, old_value)
		if not typed_dict_out.is_typed():
			return typed_dict_out
		value = typed_dict_out
	else:
		value = _coerce_value(value, target_type)
		## Refuse any value that didn't land as the target compound Variant
		## — wrong-shape dict (#123) or non-dict input like list / JSON string
		## that used to silently default-construct Vector3.ZERO (#191).
		# godot-ai-cli fork patch: Variant 显式标注（demo 工程把 INFERRED_DECLARATION 视为错误）。
		var coerce_err: Variant = _check_coerced(value, target_type)
		if coerce_err != null:
			return coerce_err

	_undo_redo.create_action("MCP: Set %s.%s" % [node.name, property])
	_undo_redo.add_do_property(node, property, value)
	_undo_redo.add_undo_property(node, property, old_value)
	if instantiated_resource:
		_undo_redo.add_do_reference(value)
	_undo_redo.commit_action()

	var result_data := {
		"path": node_path,
		"property": property,
		"value": _serialize_slot(node.get(property), scene_root),
		"old_value": _serialize_slot(old_value, scene_root),
		"undoable": true,
	}
	var warnings: Array[String] = []
	if node != scene_root and node.owner == null:
		warnings.append("Node '%s' has no owner and is not included when this scene is saved." % node_path)
	if (prop_usage & PROPERTY_USAGE_STORAGE) == 0:
		warnings.append(
			"Property '%s' lacks PROPERTY_USAGE_STORAGE and is not serialized directly. " % property
			+ "Its setter may still modify stored properties."
		)
	if not warnings.is_empty():
		result_data["warnings"] = warnings
	return {"data": result_data}


# ============================================================================
# reset_property — 需求 R-3：恢复序列化默认值并消掉 .tscn 里的覆盖行
# ============================================================================
#
# 依据（Godot 引擎源码 scene/resources/packed_scene.cpp + scene/property_utils.cpp）：
# SceneState::pack 对每条可存储属性算
#   default = PropertyUtils::get_property_default_value(node, name, &is_valid, &states_stack, true)
# 且只在 `is_valid && PropertyUtils::is_property_value_different(node, value, default)`
# 成立时才把这一行写进 .tscn。所以"撤掉覆盖行"的充要条件是把节点值设成**这一个**
# 默认值——不是"设成脚本里手写的那个数字"。get_property_default_value 自己的注释
# 写明了取值顺序（后者优先）：
#   1) 实例化/继承栈里存过的值：节点处在 instanced 子场景内时，真正的默认值是子场景
#      里那一份；当前编辑场景自身是继承场景（A extends B）时，默认值来自基场景 B 里
#      存过的那一份——这两种都不是"脚本里写的那个数"；
#   2) 最上层脚本的属性默认值（GDScript::get_property_default_value，读的是
#      update_exports 填充的 member_default_values_cache）；
#   3) 原生类默认值（ClassDB::class_get_default_property_value）。
# 于是 `set-property --value <脚本默认值>` 只在最简单的第 2 情形下等价，其余情形都会
# 留下（甚至新写）一行覆盖。本操作按同一顺序求值，并把来源写进回包的 default_source，
# 让调用方能判断这次重置依据的是什么。
#
# 可移植性约束：Node.get_scene_instance_state() / Node.get_scene_inherited_state() /
# Node.is_instance() / EditorPropertyRevert 都没绑到 GDScript（node.cpp 只绑了
# get_scene_file_path/get_owner），所以第 1 层分两处收集、共用同一套 SceneState 查询：
#   a) 继承层：当前编辑场景根自己的 scene_file_path 指向派生场景 A，load A 的 state 后
#      **跳过 A 自身**（A 的 state 只记录 A 自己加的覆盖，不是默认值来源），从
#      get_base_scene_state() 起手沿基场景链找——PropertyUtils 走到 owner 时收的正是
#      owner 的 scene_inherited_state 链；
#   b) 实例化层：沿 owner 链找「scene_file_path 非空且不是当前编辑场景根」的实例根，
#      load 它取 PackedScene.get_state()（节点本身就是实例根时从自身 state 起手）。
# 两处的相对路径都用 get_path_to 得到，属性用 SceneState 的
# get_node_path/get_node_property_name/get_node_property_value 查
# （find_node_by_path/get_property_value 同样没有绑定）。查询次序照抄 PropertyUtils
# 的 states_stack：反转后是「继承链（派生→基）」在前、「实例栈（外层→内层）」在后。
func reset_property(params: Dictionary) -> Dictionary:
	var resolved := _resolve_node(params)
	if resolved.has("error"):
		return resolved
	var node: Node = resolved.node
	var node_path: String = resolved.path
	var scene_root: Node = resolved.scene_root

	var property: String = params.get("property", "")
	if property.is_empty():
		return ErrorCodes.make(ErrorCodes.MISSING_REQUIRED_PARAM, "Missing required param: property")

	var found := false
	var prop_usage: int = 0
	for prop in node.get_property_list():
		if prop.name == property:
			found = true
			prop_usage = int(prop.get("usage", 0))
			break
	if not found:
		return ErrorCodes.make(ErrorCodes.PROPERTY_NOT_ON_CLASS, McpPropertyErrors.build_message(node, property))

	## 非存储属性直接拒绝（F-2）：pack 只写 PROPERTY_USAGE_STORAGE 的属性，重置一个
	## 不可存储的属性既撤不掉任何覆盖行，还可能真的改坏场景结构——最典型的是 Node.owner
	## （usage 不含 STORAGE）：把它置空会让该节点直接从保存的场景里消失。
	if (prop_usage & PROPERTY_USAGE_STORAGE) == 0:
		return ErrorCodes.make(
			ErrorCodes.INVALID_PARAMS,
			"Property '%s' on %s is not stored in scenes (its usage lacks PROPERTY_USAGE_STORAGE), so it has no serialized override to drop"
			% [property, node.get_class()]
		)

	var old_value: Variant = node.get(property)
	var default_info := _packer_default_value(node, property, scene_root)
	if not bool(default_info.get("valid", false)):
		return ErrorCodes.make(
			ErrorCodes.INTERNAL_ERROR,
			"Property '%s' on %s has no resolvable serialization default (no instance/inheritance-stack value, no script default, no class default), so its override cannot be dropped"
			% [property, node.get_class()]
		)
	var default_value: Variant = default_info.value
	## 检查器里被 pin 的属性会被 pack 无条件写入（_pack 的 pinned_props 分支），即使
	## 值等于默认值——这种情况必须如实上报，否则"改完覆盖行还在"看起来像本操作没生效。
	var pinned: bool = _is_pinned_property(node, property)

	_undo_redo.create_action("MCP: Reset %s.%s" % [node.name, property])
	_undo_redo.add_do_property(node, property, default_value)
	_undo_redo.add_undo_property(node, property, old_value)
	_undo_redo.commit_action()

	var current: Variant = node.get(property)
	## is_default：现在的值 == 默认值；removed_override：调用前的值 != 默认值
	## （即调用前确实有一条会被 pack 写进 .tscn 的覆盖，本次把它撤掉了）。
	## 两者都直接用 _values_differ 的返回值——它返回 true 表示"不同"，不要再加 not。
	var is_default := not _values_differ(current, default_value)
	var removed_override := _values_differ(old_value, default_value)

	return {
		"data": {
			"path": node_path,
			"property": property,
			"value": _serialize_value(current),
			"old_value": _serialize_value(old_value),
			"is_default": is_default,
			"removed_override": removed_override,
			"default_source": default_info.get("source", ""),
			"pinned": pinned,
			"undoable": true,
		}
	}


## 序列化默认值求解：PropertyUtils::get_property_default_value 的三层顺序。
## 返回 {"valid": bool, "value": Variant, "source": "inheritance_stack"|"instance_stack"|
## "script"|"class"}。
static func _packer_default_value(node: Node, property: String, scene_root: Node) -> Dictionary:
	var from_stack := _scene_stack_default(node, property, scene_root)
	if bool(from_stack.get("valid", false)):
		return from_stack

	var script: Script = node.get_script()
	if script != null:
		## Script.get_property_default_value 已绑定到 GDScript，语义与引擎内部对
		## "最上层脚本"的取值一致；没有默认值时返回 null。
		var script_default: Variant = script.get_property_default_value(property)
		if script_default != null:
			return {"valid": true, "value": script_default, "source": "script"}
		## 绑定层丢掉了 C++ 的 bool 出参（Script._get_property_default_value 只回值），
		## 所以"默认值就是 null"（未初始化的 @export var target: Node2D）与"脚本没这条
		## 属性"同形。用脚本自身的属性列表区分，前者照样算有效默认值——否则重置一个
		## 对象引用属性会错误地报"没有默认值"。
		if _script_exports_property(script, property):
			return {"valid": true, "value": null, "source": "script"}

	## 原生类默认值：裸实例（不带脚本）的构造默认值就是 ClassDB 的默认值。
	var fresh: Object = ClassDB.instantiate(node.get_class())
	if fresh == null:
		return {"valid": false}
	var has_native := false
	for prop in fresh.get_property_list():
		if prop.name == property:
			has_native = true
			break
	var native_default: Variant = fresh.get(property) if has_native else null
	if fresh is Node:
		(fresh as Node).free()
	if has_native:
		return {"valid": true, "value": native_default, "source": "class"}
	return {"valid": false}


## 脚本是否导出了这条属性（GDScript 只把 exported 成员放进 script_property_list，
## 与 member_default_values_cache 的填充条件一致）。
static func _script_exports_property(script: Script, property: String) -> bool:
	for info in script.get_script_property_list():
		if str(info.get("name", "")) == property:
			return true
	return false


## 场景栈那一层的默认值（PropertyUtils::get_node_states_stack +
## get_property_default_value 的前两步）。source 为 "inheritance_stack"（来自当前编辑
## 场景的基场景）或 "instance_stack"（来自子场景实例）。
##
## 收集与查询次序照抄 PropertyUtils：owner 链上的实例根先按「内层→外层」收集再
## reverse，再加上 owner（= 当前编辑场景根）的继承链入口，最终顺序是
## 「继承链（派生→基）」在前、「实例栈（外层→内层）」在后；每条再沿
## get_base_scene_state() 往更基的层找。
static func _scene_stack_default(node: Node, property: String, scene_root: Node) -> Dictionary:
	var entries: Array[Dictionary] = []
	var inherited := _inherited_scene_entry(node, scene_root)
	if not inherited.is_empty():
		entries.append(inherited)

	var instance_entries: Array[Dictionary] = []
	var cursor: Node = node
	while cursor != null and cursor != scene_root:
		## 子场景实例根 = 自身带 scene_file_path 且不是当前编辑场景的根。
		if not cursor.scene_file_path.is_empty():
			var packed := ResourceLoader.load(cursor.scene_file_path) as PackedScene
			if packed != null and packed.get_state() != null:
				instance_entries.append({
					"state": packed.get_state(),
					"rel": cursor.get_path_to(node),
					"source": "instance_stack",
				})
		cursor = cursor.get_owner()
	instance_entries.reverse()
	entries.append_array(instance_entries)

	for entry in entries:
		var chain: SceneState = entry.state
		while chain != null:
			var hit := _state_property_value(chain, entry.rel, property)
			if bool(hit.get("valid", false)):
				return {"valid": true, "value": hit.value, "source": entry.source}
			chain = chain.get_base_scene_state()
	return {"valid": false}


## 当前编辑场景根的"继承链入口"（F-1）：它的 scene_file_path 指向派生场景 A，A 的 state
## 记录的是 A 自己加的覆盖，不是默认值来源——PropertyUtils 收集 owner 的
## scene_inherited_state 时也只从基场景链上取值。所以这里 load A 的 state 后**跳过 A
## 自身**，从 get_base_scene_state() 起手；相对路径用 scene_root.get_path_to(node)
## （基场景与派生场景的节点相对结构一致，节点就是根时为 "."）。A 不是继承场景
## （无 base_scene，get_base_scene_state() 为 null）时返回空字典，调用方退回脚本/类默认值。
static func _inherited_scene_entry(node: Node, scene_root: Node) -> Dictionary:
	if scene_root == null or scene_root.scene_file_path.is_empty():
		return {}
	var packed := ResourceLoader.load(scene_root.scene_file_path) as PackedScene
	if packed == null or packed.get_state() == null:
		return {}
	var base_state := packed.get_state().get_base_scene_state()
	if base_state == null:
		return {}
	return {
		"state": base_state,
		"rel": scene_root.get_path_to(node),
		"source": "inheritance_stack",
	}


## 在一条 SceneState 里按相对路径定位节点并取它存过的属性值。
##
## 路径形式必须归一化：SceneState.get_node_path() 对**非根**节点给出带 "./" 前缀的形式
## （引擎内部用 "." 表示根的写法，实测 node[1] → "./BaseChild"），而 Node.get_path_to()
## 不带前缀（"BaseChild"）；直接比字符串会让实例/继承场景里的非根节点被静默漏掉，退回
## 脚本默认值——正是本层要消灭的"假成功"。这里两边都按去掉前导 "./" 后比较。
static func _state_property_value(state: SceneState, rel_path: NodePath, property: String) -> Dictionary:
	var target := _normalized_relative_path(rel_path)
	for i in state.get_node_count():
		if _normalized_relative_path(state.get_node_path(i)) != target:
			continue
		for j in state.get_node_property_count(i):
			if str(state.get_node_property_name(i, j)) == property:
				return {"valid": true, "value": state.get_node_property_value(i, j)}
		return {"valid": false}
	return {"valid": false}


## 去掉 NodePath 的前导 "./"（仅 SceneState 那一侧会出现），保留根的 "."。
static func _normalized_relative_path(path: NodePath) -> String:
	var text := str(path)
	if text.begins_with("./"):
		return text.substr(2)
	return text


## 检查器 pin（`_edit_pinned_properties_` 元数据）会让 pack 无条件写入该属性。
static func _is_pinned_property(node: Node, property: String) -> bool:
	var pinned: Variant = node.get_meta("_edit_pinned_properties_", [])
	if not (pinned is Array):
		return false
	return (pinned as Array).has(property)


## PropertyUtils::is_property_value_different 的可移植版本：两个 float 用近似比较
## （文本场景往返存在数值误差），null 对象视同 NIL。NodePath↔Node 的那两个特例只影响
## 节点引用属性，重置到默认值时两侧形态一致，直接走 `!=` 即可。
static func _values_differ(a: Variant, b: Variant) -> bool:
	if typeof(a) == TYPE_FLOAT and typeof(b) == TYPE_FLOAT:
		return not is_equal_approx(a, b)
	var left: Variant = null if (typeof(a) == TYPE_OBJECT and a == null) else a
	var right: Variant = null if (typeof(b) == TYPE_OBJECT and b == null) else b
	return left != right


# godot-ai-cli fork patch: {"$node": "<NodePath>"} 节点引用赋值——把相对目标
# 节点自身解析到的场景内节点对象赋给 Node 派生的 TYPE_OBJECT 属性（如
# @export var target: CanvasItem）。序列化由引擎负责——被引用节点与持有节点
# 同属当前编辑场景（owner 链完整）时，scene save 会写出 node_paths=["<prop>"]
# 头字段 + <prop> = NodePath("...")，与在检查器中拖入节点完全一致；被引用节点
# 若无 owner（不在场景存档内），赋值在内存中生效但不会落盘，这是引擎既有行为。
func _set_node_reference(
	node: Node,
	node_path: String,
	property: String,
	target_type: int,
	prop_hint: int,
	prop_hint_string: String,
	value: Dictionary,
	old_value: Variant
) -> Dictionary:
	# $node 必须单独出现，不允许与 __class__ 等其他键混用。
	if value.size() != 1:
		return ErrorCodes.make(
			ErrorCodes.INVALID_PARAMS,
			'"$node" cannot be combined with other keys in the value object; got keys %s' % str(value.keys()),
		)
	# 属性必须是对象槽，否则谈不上节点引用（如 position 这类 Vector2）。
	if target_type != TYPE_OBJECT:
		return ErrorCodes.make(
			ErrorCodes.INVALID_PARAMS,
			"Property '%s' is not a node reference type (declared type %s); $node only applies to Object-typed properties expecting a Node" % [
				property, type_string(target_type),
			],
		)
	var expect_err: Variant = _node_ref_expectation_error(property, prop_hint, prop_hint_string)
	if expect_err != null:
		return expect_err
	var raw: Variant = value["$node"]
	if not (raw is String or raw is StringName):
		return ErrorCodes.make(
			ErrorCodes.INVALID_PARAMS,
			'"$node" value must be a NodePath string, got %s' % type_string(typeof(raw)),
		)
	var ref_path := String(raw)
	if ref_path.is_empty():
		return ErrorCodes.make(ErrorCodes.INVALID_PARAMS, '"$node" value must not be empty')
	# NodePath 相对目标节点自身解析，与检查器里显示的引用路径语义一致。
	var target := node.get_node_or_null(NodePath(ref_path))
	if target == null:
		return ErrorCodes.make(
			ErrorCodes.NODE_NOT_FOUND,
			"Cannot resolve node reference '%s' relative to %s; check the scene structure (the path is resolved from the node that owns the property)" % [
				ref_path, node_path,
			],
		)
	var conform_err: Variant = _node_ref_conformance_error(target, property, prop_hint, prop_hint_string)
	if conform_err != null:
		return conform_err

	_undo_redo.create_action("MCP: Set %s.%s" % [node.name, property])
	_undo_redo.add_do_property(node, property, target)
	_undo_redo.add_undo_property(node, property, old_value)
	_undo_redo.commit_action()

	return {
		"data": {
			"path": node_path,
			"property": property,
			"value": _node_ref_display(node, node.get(property)),
			"old_value": _node_ref_display(node, old_value),
			"undoable": true,
		}
	}


# 校验属性期望类型为 Node 派生。返回错误字典或 null。
# - PROPERTY_HINT_NODE_TYPE：@export var x: CanvasItem 的标准形态，放行。
# - hint_string 逗号分隔的类名中有 ClassDB 已知类且任一 Node 派生：放行；
#   有已知类但无 Node 派生（如 RESOURCE_TYPE 的 "Texture2D"）：拒绝。
# - 拿不到有效 hint（hint 为 NONE 且 hint_string 为空，或只列出 ClassDB
#   不可见的脚本类）：宽容放行——无法静态证明它不是节点槽，类型安全交由
#   引擎 setter 兜底。
static func _node_ref_expectation_error(property: String, hint: int, hint_string: String) -> Variant:
	if hint == PROPERTY_HINT_NODE_TYPE:
		return null
	var any_known_class := false
	for cls in hint_string.split(",", false):
		if ClassDB.class_exists(cls):
			any_known_class = true
			if cls == "Node" or ClassDB.is_parent_class(cls, "Node"):
				return null
	if any_known_class:
		return ErrorCodes.make(
			ErrorCodes.INVALID_PARAMS,
			"Property '%s' is not a node reference type (expects %s); $node only applies to properties expecting a Node-derived object" % [
				property, hint_string,
			],
		)
	return null


# hint_string 列出 ClassDB 已知原生类时，校验解析到的节点类型符合槽位约束；
# 只含脚本类（ClassDB 不可见）时宽容放行。返回错误字典或 null。
static func _node_ref_conformance_error(target: Node, property: String, hint: int, hint_string: String) -> Variant:
	if hint != PROPERTY_HINT_NODE_TYPE or hint_string.is_empty():
		return null
	var any_known := false
	for cls in hint_string.split(",", false):
		if ClassDB.class_exists(cls):
			any_known = true
			if target.is_class(cls):
				return null
	if any_known:
		return ErrorCodes.make(
			ErrorCodes.WRONG_TYPE,
			"Resolved node %s (%s) does not satisfy property '%s' (expects %s)" % [
				str(target.get_path()), target.get_class(), property, hint_string,
			],
		)
	return null


# 节点引用属性的响应序列化：返回相对持有节点的 NodePath 字符串
# （无引用或节点已离树则 null）。
static func _node_ref_display(node: Node, value: Variant) -> Variant:
	if value is Node and node.is_inside_tree() and (value as Node).is_inside_tree():
		return str(node.get_path_to(value))
	return null


## Resolve the string value of a Node-typed property (#1144): a leading "/"
## is a clean scene path with the same forms `path` accepts; anything else
## is a NodePath relative to `node`.
static func _resolve_node_value(value: String, node: Node, scene_root: Node) -> Node:
	if value.begins_with("/"):
		return McpScenePath.resolve(value, scene_root)
	return node.get_node_or_null(NodePath(value))


## Resolve a node path aimed at a Node-typed slot — a Node export (#1144) or
## an element of a typed Array[Node] export (#1175) — and refuse targets the
## edited scene does not own. Returns the Node, or a make(...)-shaped error
## Dictionary whose message starts with `label` ("value", "element 1").
static func _resolve_node_reference(
	value: String, node: Node, scene_root: Node, node_path: String, label: String
) -> Variant:
	var target: Node = _resolve_node_value(value, node, scene_root)
	if target == null:
		return ErrorCodes.make(
			ErrorCodes.NODE_NOT_FOUND,
			"%s: no node at %s. Paths starting with \"/\" are scene paths (e.g. \"/%s/Player\"); others are relative to %s (e.g. \"../Player\")." % [
				label, value, scene_root.name, node_path,
			],
		)
	## An absolute editor-tree path ("/root", "/root/@EditorNode@/...") or
	## a relative path climbing past the root resolves to a node outside
	## the edited scene; it would commit but can never be saved with it.
	if target != scene_root and not scene_root.is_ancestor_of(target):
		return ErrorCodes.make(
			ErrorCodes.INVALID_PARAMS,
			"%s: %s resolves to a node outside the edited scene; the target must be \"/%s\" or one of its descendants" % [
				label, value, scene_root.name,
			],
		)
	return target


## Does `target` satisfy a PROPERTY_HINT_NODE_TYPE hint string? The hint is
## the exported type's name — a ClassDB class ("Control") or a script
## class_name ("Player") — and may list several, comma-separated. An empty
## hint (a plain `Node` export on some engine versions) accepts any node.
static func _node_matches_hint(target: Node, hint_string: String) -> bool:
	var any_named := false
	for hint in hint_string.split(","):
		var wanted := hint.strip_edges()
		if wanted.is_empty():
			continue
		any_named = true
		if ClassDB.class_exists(wanted):
			if target.is_class(wanted):
				return true
			continue
		var script: Variant = target.get_script()
		while script is Script:
			if String((script as Script).get_global_name()) == wanted:
				return true
			script = (script as Script).get_base_script()
	return not any_named


## set_property's response value: a Node lands as its clean scene path so the
## agent sees "/Main/Player", not Godot's object repr (#1144), including the
## elements of an Array[Node] slot (#1175); everything else serializes as
## before.
static func _serialize_slot(value: Variant, scene_root: Node) -> Variant:
	if value is Node:
		var clean := McpScenePath.from_node(value, scene_root)
		if not clean.is_empty():
			return clean
	if value is Array:
		var out: Array = []
		for item in value:
			out.append(_serialize_slot(item, scene_root))
		return out
	return _serialize_value(value)


func rename_node(params: Dictionary) -> Dictionary:
	var resolved := _resolve_node(params, true)
	if resolved.has("error"):
		return resolved
	var node: Node = resolved.node
	var node_path: String = resolved.path
	var scene_root: Node = resolved.scene_root
	var structure_error := McpNodeValidator.structure_error(node, scene_root)
	if not structure_error.is_empty():
		return structure_error

	var new_name: String = params.get("new_name", "")
	if new_name.is_empty():
		return ErrorCodes.make(ErrorCodes.MISSING_REQUIRED_PARAM, "Missing required param: new_name")

	## The scene root's name is baked into the .tscn serialization and is
	## referenced by every NodePath that starts with `/<root>` (AnimationPlayer
	## tracks, RemoteTransform3D targets, exported NodePath @vars, etc.).
	## Renaming it silently breaks those references. The MCP tool's docstring
	## has always promised "Cannot rename the scene root" — enforce it. #122
	if node == scene_root:
		return ErrorCodes.make(ErrorCodes.INVALID_PARAMS, "Cannot rename the scene root")

	if new_name.validate_node_name() != new_name:
		return ErrorCodes.make(ErrorCodes.VALUE_OUT_OF_RANGE, "Invalid characters in name: %s" % new_name)

	var old_name := String(node.name)
	if old_name == new_name:
		return {
			"data": {
				"path": node_path,
				"name": new_name,
				"old_name": old_name,
				"unchanged": true,
				"undoable": false,
				"reason": "Name unchanged",
			}
		}

	var parent := node.get_parent()
	for sibling in parent.get_children():
		if sibling != node and String(sibling.name) == new_name:
			return ErrorCodes.make(ErrorCodes.INVALID_PARAMS, "A sibling already has the name '%s'" % new_name)

	_undo_redo.create_action("MCP: Rename %s to %s" % [old_name, new_name])
	_undo_redo.add_do_property(node, "name", new_name)
	_undo_redo.add_undo_property(node, "name", old_name)
	_undo_redo.commit_action()

	return {
		"data": {
			"path": McpScenePath.from_node(node, scene_root),
			"old_path": node_path,
			"name": String(node.name),
			"old_name": old_name,
			"undoable": true,
		}
	}


func duplicate_node(params: Dictionary) -> Dictionary:
	var resolved := _resolve_node(params)
	if resolved.has("error"):
		return resolved
	var node: Node = resolved.node
	var node_path: String = resolved.path
	var scene_root: Node = resolved.scene_root

	# godot-ai-cli fork patch: Variant 显式标注（demo 工程把 INFERRED_DECLARATION 视为错误）。
	var root_err: Variant = _reject_if_scene_root(node, scene_root, "duplicate")
	if root_err != null:
		return root_err

	var parent := node.get_parent()
	var write_error := McpNodeValidator.writable_error(parent, scene_root)
	if not write_error.is_empty():
		return write_error

	var dup: Node = node.duplicate()
	if dup == null:
		return ErrorCodes.make(ErrorCodes.INTERNAL_ERROR, "Failed to duplicate node")

	# Apply optional name
	var new_name: String = params.get("name", "")
	if not new_name.is_empty():
		dup.name = new_name

	## Ported from upstream PR #927 (issue #904). Record descendant owners
	## inside the action so redo restores them. Undo is just remove_child of
	## the copy; descendants live on `dup` via add_do_reference and do not need
	## their own undo set_owner.
	var descendants := _collect_descendants(dup)

	_undo_redo.create_action("MCP: Duplicate %s" % node.name)
	_undo_redo.add_do_method(parent, "add_child", dup, true)
	_undo_redo.add_do_method(dup, "set_owner", scene_root)
	for child in descendants:
		_undo_redo.add_do_method(child, "set_owner", scene_root)
	_undo_redo.add_do_reference(dup)
	_undo_redo.add_undo_method(parent, "remove_child", dup)
	_undo_redo.commit_action()

	return {
		"data": {
			"path": McpScenePath.from_node(dup, scene_root),
			"original_path": node_path,
			"name": dup.name,
			"type": dup.get_class(),
			"undoable": true,
		}
	}


func move_node(params: Dictionary) -> Dictionary:
	var resolved := _resolve_node(params, true)
	if resolved.has("error"):
		return resolved
	var node: Node = resolved.node
	var node_path: String = resolved.path
	var scene_root: Node = resolved.scene_root
	var structure_error := McpNodeValidator.structure_error(node, scene_root)
	if not structure_error.is_empty():
		return structure_error

	# godot-ai-cli fork patch: Variant 显式标注（demo 工程把 INFERRED_DECLARATION 视为错误）。
	var root_err: Variant = _reject_if_scene_root(node, scene_root, "reorder")
	if root_err != null:
		return root_err

	if not "index" in params:
		return ErrorCodes.make(ErrorCodes.MISSING_REQUIRED_PARAM, "Missing required param: index")

	var new_index: int = params.get("index", 0)
	var parent := node.get_parent()
	var old_index := node.get_index()
	var sibling_count := parent.get_child_count()

	if new_index < 0 or new_index >= sibling_count:
		return ErrorCodes.make(ErrorCodes.VALUE_OUT_OF_RANGE, "Index %d out of range (0..%d)" % [new_index, sibling_count - 1])

	_undo_redo.create_action("MCP: Move %s to index %d" % [node.name, new_index])
	_undo_redo.add_do_method(parent, "move_child", node, new_index)
	_undo_redo.add_undo_method(parent, "move_child", node, old_index)
	_undo_redo.commit_action()

	return {
		"data": {
			"path": node_path,
			"old_index": old_index,
			"new_index": new_index,
			"undoable": true,
		}
	}


func add_to_group(params: Dictionary) -> Dictionary:
	var resolved := _resolve_node(params, true)
	if resolved.has("error"):
		return resolved
	var node: Node = resolved.node
	var node_path: String = resolved.path

	var group_value: Variant = params.get("group", "")
	# godot-ai-cli fork patch: Variant 显式标注（demo 工程把 INFERRED_DECLARATION 视为错误）。
	var type_err: Variant = McpParamValidators.require_string("group", group_value)
	if type_err != null:
		return type_err
	var group := String(group_value)
	if group.is_empty():
		return ErrorCodes.make(ErrorCodes.MISSING_REQUIRED_PARAM, "Missing required param: group")

	if node.is_in_group(group):
		return {"data": {"path": node_path, "group": group, "already_member": true, "undoable": false, "reason": "No change made"}}

	_undo_redo.create_action("MCP: Add %s to group %s" % [node.name, group])
	_undo_redo.add_do_method(node, "add_to_group", group, true)
	_undo_redo.add_undo_method(node, "remove_from_group", group)
	_undo_redo.commit_action()

	return {
		"data": {
			"path": node_path,
			"group": group,
			"undoable": true,
		}
	}


func remove_from_group(params: Dictionary) -> Dictionary:
	var resolved := _resolve_node(params, true)
	if resolved.has("error"):
		return resolved
	var node: Node = resolved.node
	var node_path: String = resolved.path

	var group_value: Variant = params.get("group", "")
	# godot-ai-cli fork patch: Variant 显式标注（demo 工程把 INFERRED_DECLARATION 视为错误）。
	var type_err: Variant = McpParamValidators.require_string("group", group_value)
	if type_err != null:
		return type_err
	var group := String(group_value)
	if group.is_empty():
		return ErrorCodes.make(ErrorCodes.MISSING_REQUIRED_PARAM, "Missing required param: group")

	if not node.is_in_group(group):
		return {"data": {"path": node_path, "group": group, "not_member": true, "undoable": false, "reason": "Node not in group"}}

	_undo_redo.create_action("MCP: Remove %s from group %s" % [node.name, group])
	_undo_redo.add_do_method(node, "remove_from_group", group)
	_undo_redo.add_undo_method(node, "add_to_group", group, true)
	_undo_redo.commit_action()

	return {
		"data": {
			"path": node_path,
			"group": group,
			"undoable": true,
		}
	}


func set_selection(params: Dictionary) -> Dictionary:
	var paths: Array = params.get("paths", [])
	var _scene_check := McpNodeValidator.require_scene_or_error()
	if _scene_check.has("error"):
		return _scene_check
	var scene_root: Node = _scene_check.scene_root

	var selection := EditorInterface.get_selection()
	selection.clear()

	var selected: Array[String] = []
	var not_found: Array[String] = []
	for path_variant in paths:
		var path: String = str(path_variant)
		var node := McpScenePath.resolve(path, scene_root)
		if node:
			selection.add_node(node)
			selected.append(path)
		else:
			not_found.append(path)

	return {
		"data": {
			"selected": selected,
			"not_found": not_found,
			"count": selected.size(),
			"undoable": false,
			"reason": "Selection changes are not tracked in undo history",
		}
	}


## All descendants of `node` (not including `node` itself), depth-first.
## Used to record per-child set_owner inside an undo action without targeting
## the handler as an UndoRedo receiver (upstream PR #927 / issue #904).
static func _collect_descendants(node: Node) -> Array[Node]:
	var out: Array[Node] = []
	for child in node.get_children():
		out.append(child)
		out.append_array(_collect_descendants(child))
	return out


## Canonical dict-key sets for dict→Variant coercion. Alpha on `COLOR_KEYS`
## is optional — the coercer defaults it to 1.0 when absent.
const VECTOR2_KEYS: Array[String] = ["x", "y"]
const VECTOR3_KEYS: Array[String] = ["x", "y", "z"]
const VECTOR4_KEYS: Array[String] = ["x", "y", "z", "w"]
const COLOR_KEYS: Array[String] = ["r", "g", "b"]


## End-to-end coerce check for compound JSON-shaped targets
## (Vector2/Vector3/Color). Returns a full `make(...)`-shaped error dict
## if `value` didn't land as the target Variant after `_coerce_value`,
## else null. Wrong-shape dicts get the `_check_dict_coerce_failed`
## message (expected-vs-got keys); non-dict inputs (Array, String,
## primitive) name the received type and a JSON shape hint. No-op for
## non-compound targets — Godot's setter handles those.
##
## Used by set_property, resource_handler, and validation handlers
## (curve, texture). Issue #191 — passing a list, JSON string, or
## anything else to a Vector3 property used to silently store
## Vector3.ZERO; this gates that path.
static func _check_coerced(value: Variant, target_type: int, prefix: String = "") -> Variant:
	var ok := false
	match target_type:
		TYPE_VECTOR2:
			ok = value is Vector2
		TYPE_VECTOR3:
			ok = value is Vector3
		TYPE_COLOR:
			ok = value is Color
		TYPE_PACKED_BYTE_ARRAY:
			var byte_err := _packed_byte_array_error(value)
			if byte_err != null:
				return ErrorCodes.prefix_message(byte_err, prefix)
			ok = value is PackedByteArray
		TYPE_PACKED_VECTOR2_ARRAY:
			ok = value is PackedVector2Array
		TYPE_PACKED_VECTOR3_ARRAY:
			ok = value is PackedVector3Array
		TYPE_PACKED_VECTOR4_ARRAY:
			ok = value is PackedVector4Array
		TYPE_PACKED_COLOR_ARRAY:
			ok = value is PackedColorArray
		TYPE_PACKED_INT32_ARRAY:
			ok = value is PackedInt32Array
		TYPE_PACKED_INT64_ARRAY:
			ok = value is PackedInt64Array
		TYPE_PACKED_FLOAT32_ARRAY:
			ok = value is PackedFloat32Array
		TYPE_PACKED_FLOAT64_ARRAY:
			ok = value is PackedFloat64Array
		TYPE_PACKED_STRING_ARRAY:
			ok = value is PackedStringArray
		TYPE_VECTOR2I: ok = value is Vector2i
		TYPE_VECTOR3I: ok = value is Vector3i
		TYPE_VECTOR4: ok = value is Vector4
		TYPE_VECTOR4I: ok = value is Vector4i
		TYPE_QUATERNION: ok = value is Quaternion
		TYPE_RECT2: ok = value is Rect2
		TYPE_RECT2I: ok = value is Rect2i
		TYPE_AABB: ok = value is AABB
		TYPE_PLANE: ok = value is Plane
		TYPE_BASIS: ok = value is Basis
		TYPE_TRANSFORM2D: ok = value is Transform2D
		TYPE_TRANSFORM3D: ok = value is Transform3D
		TYPE_PROJECTION: ok = value is Projection
		_:
			# null / untyped-TYPE_NIL / already-correct-type are handled by
			# Godot's setter; anything else would silently no-op, so error.
			if value == null or target_type == TYPE_NIL or typeof(value) == target_type:
				return null
			var unsupported := ErrorCodes.make(
				ErrorCodes.WRONG_TYPE,
				"Cannot write %s to a %s property; godot-ai has no coercion for that type" % [
					type_string(typeof(value)), type_string(target_type),
				],
			)
			return ErrorCodes.prefix_message(unsupported, prefix)
	if ok:
		return null
	# godot-ai-cli fork patch: Variant 显式标注（demo 工程把 INFERRED_DECLARATION 视为错误）。
	var dict_err: Variant = _check_dict_coerce_failed(value, target_type)
	if dict_err != null:
		return ErrorCodes.prefix_message(dict_err, prefix)
	## Wording stays neutral on shape — `_shape_hint` already produces a
	## dict-shaped string for Vector2/3/Color and a list-shaped one for
	## the Packed*Array slots. The old "expected a dict like [...]" phrasing
	## read self-contradictory for packed targets (PR #424 review).
	var err := ErrorCodes.make(
		ErrorCodes.WRONG_TYPE,
		"Cannot coerce %s to %s; expected %s" % [
			type_string(typeof(value)), type_string(target_type), _shape_hint(target_type),
		],
	)
	return ErrorCodes.prefix_message(err, prefix)


## Build a "{\"x\":1,...}" hint string from the canonical key constants
## so adding a key (e.g. Vector4) only touches VECTORN_KEYS. Packed*Array
## targets short-circuit to a literal list-shaped hint.
static func _shape_hint(target_type: int) -> String:
	match target_type:
		TYPE_PACKED_BYTE_ARRAY:
			return "a list of whole numbers 0..255 (at most %d bytes)" % MAX_PACKED_BYTE_ARRAY_SIZE
		TYPE_PACKED_VECTOR2_ARRAY:
			return "[{\"x\":0,\"y\":0}, ...]"
		TYPE_PACKED_VECTOR3_ARRAY:
			return "[{\"x\":0,\"y\":0,\"z\":0}, ...]"
		TYPE_PACKED_VECTOR4_ARRAY:
			return "[{\"x\":0,\"y\":0,\"z\":0,\"w\":0}, ...]"
		TYPE_PACKED_COLOR_ARRAY:
			return "[{\"r\":0,\"g\":0,\"b\":0,\"a\":1}, ...]"
		TYPE_PACKED_INT32_ARRAY, TYPE_PACKED_INT64_ARRAY:
			return "[int, ...]"
		TYPE_PACKED_FLOAT32_ARRAY, TYPE_PACKED_FLOAT64_ARRAY:
			return "[float, ...]"
		TYPE_PACKED_STRING_ARRAY:
			return "[\"...\", ...]"
		TYPE_VECTOR2I:
			return "{\"x\":0,\"y\":0}"
		TYPE_VECTOR3I:
			return "{\"x\":0,\"y\":0,\"z\":0}"
		TYPE_VECTOR4, TYPE_VECTOR4I, TYPE_QUATERNION:
			return "{\"x\":0,\"y\":0,\"z\":0,\"w\":0}"
		TYPE_RECT2, TYPE_RECT2I, TYPE_AABB:
			return "{\"position\":{...},\"size\":{...}}"
		TYPE_PLANE:
			return "{\"normal\":{...},\"d\":0}"
		TYPE_BASIS:
			return "{\"x\":{...},\"y\":{...},\"z\":{...}}"
		TYPE_TRANSFORM2D:
			return "{\"x\":{...},\"y\":{...},\"origin\":{...}}"
		TYPE_TRANSFORM3D:
			return "{\"basis\":{...},\"origin\":{...}}"
		TYPE_PROJECTION:
			return "{\"x\":{...},\"y\":{...},\"z\":{...},\"w\":{...}}"
	var keys: Array[String] = []
	match target_type:
		TYPE_VECTOR2: keys = VECTOR2_KEYS
		TYPE_VECTOR3: keys = VECTOR3_KEYS
		TYPE_COLOR: keys = COLOR_KEYS
	var pairs: Array[String] = []
	for k in keys:
		pairs.append("\"%s\":0" % k)
	return "{" + ",".join(pairs) + "}"


## Detect a failed dict→typed-Variant coercion. Returns an INVALID_PARAMS
## error dict if `value` is still a Dictionary after a coercion attempt
## targeting a Vector2/Vector3/Color slot, else null. Message names the
## expected keys and the keys actually received so agents self-correct
## on the next retry.
static func _check_dict_coerce_failed(value: Variant, target_type: int) -> Variant:
	if not (value is Dictionary):
		return null
	var expected: Array[String] = []
	var type_name := ""
	match target_type:
		TYPE_VECTOR2:
			expected = VECTOR2_KEYS
			type_name = "Vector2"
		TYPE_VECTOR3:
			expected = VECTOR3_KEYS
			type_name = "Vector3"
		TYPE_COLOR:
			expected = COLOR_KEYS
			type_name = "Color"
		_:
			return null
	var got_keys: Array = (value as Dictionary).keys()
	return ErrorCodes.make(
		ErrorCodes.WRONG_TYPE,
		"Cannot coerce dict to %s: expected keys %s; got %s" % [type_name, str(expected), str(got_keys)]
	)


## Coerce JSON-shaped values into Godot Variants when the target property
## type is known. Returns the coerced value on success, or the input
## unchanged on failure — callers detect the type mismatch via an
## `is <Type>` check (curve_handler, texture_handler) or via the
## `_check_dict_coerce_failed` helper (set_property, resource_handler).
##
## Dictionary→Vector2/Vector3/Color cases REQUIRE all canonical keys;
## wrong-shape dicts flow through unchanged. See issue #123 — previous
## `dict.get(key, 0)` defaults silently zero-filled missing axes.
static func _coerce_value(value: Variant, target_type: int) -> Variant:
	match target_type:
		TYPE_PACKED_BYTE_ARRAY:
			if value is Array and _packed_byte_array_error(value) == null:
				return PackedByteArray(value)
		## Vector2/Vector3/Color route through the canonical strict parser
		## (#714): same dict/array/string shapes as every other handler, and
		## non-numeric components fall through (returning the original
		## value) so _check_coerced flags them instead of crashing a typed
		## constructor or silently writing black/zeros.
		TYPE_VECTOR2:
			var v2 = McpJsonValues.parse_vector2(value)
			if v2 != null:
				return v2
		TYPE_VECTOR3:
			var v3 = McpJsonValues.parse_vector3(value)
			if v3 != null:
				return v3
		TYPE_COLOR:
			var col = McpJsonValues.parse_color(value)
			if col != null:
				return col
		TYPE_BOOL:
			if value is float or value is int:
				return bool(value)
		TYPE_INT:
			if value is float:
				return int(value)
		TYPE_FLOAT:
			if value is int:
				return float(value)
			if value is String:
				## #964: some MCP clients stringify float arguments ("4.0").
				## Accept strictly-numeric strings; unparseable ones flow
				## through unchanged so _check_coerced raises the typed
				## WRONG_TYPE error instead of a silent zero/null write.
				var parsed: Variant = McpJsonValues.parse_float(value)
				if parsed != null:
					return parsed
		TYPE_STRING_NAME:
			if value is String:
				return StringName(value)
		TYPE_NODE_PATH:
			if value is String:
				return NodePath(value)
			if value == null:
				return NodePath()
		TYPE_OBJECT:
			# Resource loading is handled in set_property so we can return a
			# typed error; here we only pass through cleared values.
			if value == null:
				return null
		TYPE_ARRAY:
			if value is Array:
				return value
		TYPE_DICTIONARY:
			if value is Dictionary:
				return value
		TYPE_PACKED_VECTOR2_ARRAY:
			if value is Array:
				var out := PackedVector2Array()
				for item in value:
					if item is Vector2:
						out.append(item)
					elif item is Dictionary and item.has_all(VECTOR2_KEYS):
						out.append(Vector2(item["x"], item["y"]))
					else:
						return value  # leave for _check_coerced to flag
				return out
		TYPE_PACKED_VECTOR3_ARRAY:
			if value is Array:
				var out := PackedVector3Array()
				for item in value:
					if item is Vector3:
						out.append(item)
					elif item is Dictionary and item.has_all(VECTOR3_KEYS):
						out.append(Vector3(item["x"], item["y"], item["z"]))
					else:
						return value
				return out
		TYPE_PACKED_VECTOR4_ARRAY:
			if value is Array:
				var out := PackedVector4Array()
				for item in value:
					if item is Vector4:
						out.append(item)
					elif item is Dictionary and item.has_all(VECTOR4_KEYS):
						out.append(Vector4(item["x"], item["y"], item["z"], item["w"]))
					else:
						return value
				return out
		TYPE_PACKED_COLOR_ARRAY:
			if value is Array:
				var out := PackedColorArray()
				for item in value:
					if item is Color:
						out.append(item)
					elif item is Dictionary and item.has_all(COLOR_KEYS):
						out.append(Color(item["r"], item["g"], item["b"], item.get("a", 1.0)))
					elif item is String:
						out.append(Color(item))
					else:
						return value
				return out
		TYPE_PACKED_INT32_ARRAY, TYPE_PACKED_INT64_ARRAY:
			if value is Array:
				var out: Variant = PackedInt32Array() if target_type == TYPE_PACKED_INT32_ARRAY else PackedInt64Array()
				for item in value:
					if item is int or item is float:
						out.append(int(item))
					else:
						return value
				return out
		TYPE_PACKED_FLOAT32_ARRAY, TYPE_PACKED_FLOAT64_ARRAY:
			if value is Array:
				var out: Variant = PackedFloat32Array() if target_type == TYPE_PACKED_FLOAT32_ARRAY else PackedFloat64Array()
				for item in value:
					if item is float or item is int:
						out.append(float(item))
					else:
						return value
				return out
		TYPE_PACKED_STRING_ARRAY:
			if value is Array:
				var out := PackedStringArray()
				for item in value:
					if item is String:
						out.append(item)
					else:
						return value
				return out
		TYPE_VECTOR2I:
			if value is Dictionary and value.has_all(VECTOR2_KEYS):
				return Vector2i(int(value["x"]), int(value["y"]))
		TYPE_VECTOR3I:
			if value is Dictionary and value.has_all(VECTOR3_KEYS):
				return Vector3i(int(value["x"]), int(value["y"]), int(value["z"]))
		TYPE_VECTOR4:
			if value is Dictionary and value.has_all(VECTOR4_KEYS):
				return Vector4(value["x"], value["y"], value["z"], value["w"])
		TYPE_VECTOR4I:
			if value is Dictionary and value.has_all(VECTOR4_KEYS):
				return Vector4i(int(value["x"]), int(value["y"]), int(value["z"]), int(value["w"]))
		TYPE_QUATERNION:
			if value is Dictionary and value.has_all(VECTOR4_KEYS):
				return Quaternion(value["x"], value["y"], value["z"], value["w"])
		TYPE_RECT2:
			if value is Dictionary and value.has("position") and value.has("size"):
				var p: Variant = _coerce_value(value["position"], TYPE_VECTOR2)
				var s: Variant = _coerce_value(value["size"], TYPE_VECTOR2)
				if p is Vector2 and s is Vector2:
					return Rect2(p, s)
		TYPE_RECT2I:
			if value is Dictionary and value.has("position") and value.has("size"):
				var p: Variant = _coerce_value(value["position"], TYPE_VECTOR2I)
				var s: Variant = _coerce_value(value["size"], TYPE_VECTOR2I)
				if p is Vector2i and s is Vector2i:
					return Rect2i(p, s)
		TYPE_AABB:
			if value is Dictionary and value.has("position") and value.has("size"):
				var p: Variant = _coerce_value(value["position"], TYPE_VECTOR3)
				var s: Variant = _coerce_value(value["size"], TYPE_VECTOR3)
				if p is Vector3 and s is Vector3:
					return AABB(p, s)
		TYPE_PLANE:
			if value is Dictionary and value.has("normal") and value.has("d"):
				var n: Variant = _coerce_value(value["normal"], TYPE_VECTOR3)
				if n is Vector3:
					return Plane(n, float(value["d"]))
		TYPE_BASIS:
			if value is Dictionary and value.has_all(["x", "y", "z"]):
				var bx: Variant = _coerce_value(value["x"], TYPE_VECTOR3)
				var by: Variant = _coerce_value(value["y"], TYPE_VECTOR3)
				var bz: Variant = _coerce_value(value["z"], TYPE_VECTOR3)
				if bx is Vector3 and by is Vector3 and bz is Vector3:
					return Basis(bx, by, bz)
		TYPE_TRANSFORM2D:
			if value is Dictionary and value.has_all(["x", "y", "origin"]):
				var tx: Variant = _coerce_value(value["x"], TYPE_VECTOR2)
				var ty: Variant = _coerce_value(value["y"], TYPE_VECTOR2)
				var to_: Variant = _coerce_value(value["origin"], TYPE_VECTOR2)
				if tx is Vector2 and ty is Vector2 and to_ is Vector2:
					return Transform2D(tx, ty, to_)
		TYPE_TRANSFORM3D:
			if value is Dictionary and value.has("basis") and value.has("origin"):
				var b: Variant = _coerce_value(value["basis"], TYPE_BASIS)
				var o: Variant = _coerce_value(value["origin"], TYPE_VECTOR3)
				if b is Basis and o is Vector3:
					return Transform3D(b, o)
		TYPE_PROJECTION:
			if value is Dictionary and value.has_all(VECTOR4_KEYS):
				var px: Variant = _coerce_value(value["x"], TYPE_VECTOR4)
				var py: Variant = _coerce_value(value["y"], TYPE_VECTOR4)
				var pz: Variant = _coerce_value(value["z"], TYPE_VECTOR4)
				var pw: Variant = _coerce_value(value["w"], TYPE_VECTOR4)
				if px is Vector4 and py is Vector4 and pz is Vector4 and pw is Vector4:
					return Projection(px, py, pz, pw)
	return value


static func _packed_byte_array_error(value: Variant) -> Variant:
	if not (value is Array or value is PackedByteArray):
		return ErrorCodes.make(ErrorCodes.WRONG_TYPE, "PackedByteArray requires %s; got %s" % [_shape_hint(TYPE_PACKED_BYTE_ARRAY), type_string(typeof(value))])
	if value.size() > MAX_PACKED_BYTE_ARRAY_SIZE:
		return ErrorCodes.make(ErrorCodes.VALUE_OUT_OF_RANGE, "PackedByteArray exceeds the %d-byte limit (got %d)" % [MAX_PACKED_BYTE_ARRAY_SIZE, value.size()])
	if value is Array:
		for i in value.size():
			var item: Variant = value[i]
			if not (item is int or item is float):
				return ErrorCodes.make(ErrorCodes.WRONG_TYPE, "PackedByteArray element %d must be a whole number 0..255; got %s" % [i, type_string(typeof(item))])
			if not is_finite(float(item)) or item < 0 or item > 255 or float(item) != floorf(float(item)):
				return ErrorCodes.make(ErrorCodes.VALUE_OUT_OF_RANGE, "PackedByteArray element %d must be a whole number 0..255; got %s" % [i, str(item)])
	return null


## Fill a typed `Array[T]` slot from a JSON list (#612 stage 1: value-element
## types). `slot_value` is the property's current typed Array — Godot's getter
## returns the (possibly empty) typed container, which carries the element
## type, so no PROPERTY_HINT_TYPE_STRING parsing is needed. Elements coerce
## one at a time through the existing `_coerce_value` / `_check_coerced`
## pair, then bulk-move via `Array.assign()` with a post-assign size check,
## so a wrong element can never silently drop the write: it errors naming
## the element index. Returns the filled typed Array on success, or a
## `make(...)`-shaped error Dictionary (callers discriminate on
## `result is Dictionary` — a successful result is always an Array).
##
## Object elements (Array[Texture2D], Array[MyResource], ...) coerce per
## element through `_coerce_object_element` (#612 stage 2), mirroring the
## single-slot TYPE_OBJECT paths: res:// strings load, {"__class__": ...}
## instantiates, and each landed element is conformance-checked against the
## slot's element class/script so a wrong-class Resource errors naming the
## index instead of being rejected wholesale by `assign`.
##
## Node elements (Array[Node3D], Array[MyNodeClass], ...) take node paths
## instead (#1175), resolved per element with the #1144 rules when the
## caller passes the owning `node` (set_property does; resource writes
## don't, since a Resource can't hold scene node references).
static func _coerce_typed_array(
	value: Variant,
	slot_value: Array,
	prefix: String = "",
	node: Node = null,
	scene_root: Node = null,
	node_path: String = "",
	depth: int = 0,
) -> Variant:
	var elem_label := _typed_array_element_label(slot_value)
	if not (value is Array):
		var err := ErrorCodes.make(
			ErrorCodes.WRONG_TYPE,
			"Cannot write %s to a typed Array[%s] property; expected a list" % [
				type_string(typeof(value)), elem_label,
			],
		)
		return ErrorCodes.prefix_message(err, prefix)
	var elem_type := slot_value.get_typed_builtin()
	var node_elements := node != null and scene_root != null and _typed_array_holds_nodes(slot_value)
	var staging: Array = []
	var in_list: Array = value
	for i in in_list.size():
		var elem_prefix := ("element %d" % i) if prefix.is_empty() else "%s element %d" % [prefix, i]
		var coerced: Variant
		if elem_type == TYPE_OBJECT:
			var elem: Variant = in_list[i]
			if node_elements and elem is String and not (elem as String).is_empty():
				coerced = _resolve_node_reference(elem, node, scene_root, node_path, elem_prefix)
			else:
				coerced = _coerce_object_element(elem, elem_prefix, depth)
			if coerced is Dictionary:
				## Object elements are never legit Dictionaries (a dict input
				## is either {"__class__"} — consumed above — or an error), so
				## a Dictionary return is unambiguously the error envelope.
				return coerced
			if coerced != null and not _object_element_conforms(coerced, slot_value):
				var conform_err := ErrorCodes.make(
					ErrorCodes.WRONG_TYPE,
					"element is %s, which is not a %s" % [
						(coerced as Object).get_class(), elem_label,
					],
				)
				return ErrorCodes.prefix_message(conform_err, elem_prefix)
		else:
			coerced = _coerce_value(in_list[i], elem_type)
			# godot-ai-cli fork patch: Variant 显式标注（demo 工程把 INFERRED_DECLARATION 视为错误）。
			var elem_err: Variant = _check_coerced(coerced, elem_type, elem_prefix)
			if elem_err != null:
				return elem_err
			if coerced == null:
				## Prefix with `elem_prefix` (which already folds in `prefix`),
				## not `prefix` again — the latter double-stamped the property
				## context (PR #682 review). Object arrays allow null entries
				## (Godot typed object arrays store null); value-type arrays
				## don't.
				var null_err := ErrorCodes.make(
					ErrorCodes.WRONG_TYPE,
					"cannot store null in Array[%s]" % elem_label,
				)
				return ErrorCodes.prefix_message(null_err, elem_prefix)
		staging.append(coerced)
	var out := slot_value.duplicate()
	out.clear()
	out.assign(staging)
	if out.size() != staging.size():
		## Backstop for element shapes `_check_coerced` waves through but the
		## typed container still rejects — `assign` loud-rejects and leaves a
		## short array, which without this check would be a partial write.
		var assign_err := ErrorCodes.make(
			ErrorCodes.WRONG_TYPE,
			"Array[%s] element conversion failed during assign (%d of %d elements landed)" % [
				elem_label, out.size(), staging.size(),
			],
		)
		return ErrorCodes.prefix_message(assign_err, prefix)
	return out


## "int" / "Vector3" / "Texture2D" / "MyItemData" — element-type name of a
## typed Array slot, for error messages.
static func _typed_array_element_label(slot_value: Array) -> String:
	if slot_value.get_typed_builtin() == TYPE_OBJECT:
		return _object_type_label(slot_value.get_typed_class_name(), slot_value.get_typed_script())
	return type_string(slot_value.get_typed_builtin())


## True when an object-typed Array slot holds Nodes (Array[Node3D], or a
## script class extending Node), so its string elements are node paths
## (#1175) rather than resource paths.
static func _typed_array_holds_nodes(slot_value: Array) -> bool:
	if slot_value.get_typed_builtin() != TYPE_OBJECT:
		return false
	var cls := String(slot_value.get_typed_class_name())
	var script: Variant = slot_value.get_typed_script()
	if script is Script:
		cls = String((script as Script).get_instance_base_type())
	return not cls.is_empty() and ClassDB.is_parent_class(cls, "Node")


## Coerce one element of an object-typed Array (#612 stage 2). Mirrors the
## single-slot TYPE_OBJECT paths in set_property: a res:// path string loads
## the Resource; {"__class__": "X", ...} (including the #206 stringified
## form) instantiates via ResourceHandler and applies the remaining keys;
## "" / null store a null entry (typed object arrays allow them). Returns
## the Object (or null), or a make(...)-shaped error Dictionary with
## `elem_prefix` already folded in.
static func _coerce_object_element(elem: Variant, elem_prefix: String, depth: int = 0) -> Variant:
	if elem == null:
		return null
	if elem is Object:
		return elem
	if elem is String and (elem as String).begins_with("{"):
		var json := JSON.new()
		if json.parse(elem) == OK and json.data is Dictionary and (json.data as Dictionary).has("__class__"):
			elem = json.data
	if elem is String:
		if String(elem).is_empty():
			return null
		var path_err = McpPathValidator.loadable_error(elem, "value")
		if path_err != null:
			return ErrorCodes.prefix_message(path_err, elem_prefix)
		if not ResourceLoader.exists(elem):
			return ErrorCodes.prefix_message(
				ErrorCodes.make(ErrorCodes.RESOURCE_NOT_FOUND, "Resource not found: %s" % elem),
				elem_prefix,
			)
		var loaded := ResourceLoader.load(elem)
		if loaded == null:
			return ErrorCodes.prefix_message(
				ErrorCodes.make(ErrorCodes.RESOURCE_NOT_FOUND, "Resource not found: %s" % elem),
				elem_prefix,
			)
		return loaded
	if elem is Dictionary and (elem as Dictionary).has("__class__"):
		var type_str: String = (elem as Dictionary).get("__class__", "")
		# godot-ai-cli fork patch: Variant 显式标注（demo 工程把 INFERRED_DECLARATION 视为错误）。
		var made: Variant = ResourceHandler._instantiate_resource(type_str)
		if made is Dictionary:
			return ErrorCodes.prefix_message(made, elem_prefix)
		var res: Resource = made
		var remaining: Dictionary = (elem as Dictionary).duplicate()
		remaining.erase("__class__")
		if not remaining.is_empty():
			var apply_err: Variant = ResourceHandler._apply_resource_properties(res, remaining, depth + 1)
			if apply_err != null:
				return ErrorCodes.prefix_message(apply_err, elem_prefix)
		return res
	return ErrorCodes.prefix_message(
		ErrorCodes.make(
			ErrorCodes.WRONG_TYPE,
			'cannot convert %s to an Object element; pass a res:// path or {"__class__": ...}'
			% type_string(typeof(elem)),
		),
		elem_prefix,
	)


## True when `elem` satisfies the object-typed slot's element constraint —
## script type when the slot is Array[MyScriptClass], native class
## otherwise. Checked per element so a wrong-class Resource errors naming
## the index instead of being rejected wholesale by `Array.assign()`.
static func _object_element_conforms(elem: Object, slot_value: Array) -> bool:
	return _object_conforms(elem, slot_value.get_typed_class_name(), slot_value.get_typed_script())


## Shared class/script conformance predicate for typed Array elements and
## typed Dictionary values (#612 stages 2–3).
static func _object_conforms(elem: Object, cls_name: StringName, script: Variant) -> bool:
	if script is Script:
		return is_instance_of(elem, script)
	var cls := String(cls_name)
	return cls.is_empty() or elem.is_class(cls)


## Fill a typed `Dictionary[K, V]` slot from a JSON object (#612 stage 3).
## `slot_value` is the property's current typed Dictionary — the getter
## returns the (possibly empty) typed container carrying both constraint
## sides. Keys coerce via `_coerce_typed_dict_key` (JSON object keys are
## always Strings, so int/float/StringName key slots parse the string and
## fail closed on anything inexact); values mirror the typed-array element
## rules — object values through `_coerce_object_element` + conformance,
## everything else through `_coerce_value`/`_check_coerced`. Never partial:
## any bad key or value errors naming the key and nothing is written.
##
## Returns the filled TYPED Dictionary on success or an UNTYPED
## `make(...)`-shaped error Dictionary — callers discriminate on
## `is_typed()`, since a success result is always a duplicate of the typed
## slot and error envelopes are plain dicts.
static func _coerce_typed_dictionary(
	value: Variant, slot_value: Dictionary, prefix: String = "", depth: int = 0,
) -> Dictionary:
	var label := _typed_dictionary_label(slot_value)
	if not (value is Dictionary):
		var err := ErrorCodes.make(
			ErrorCodes.WRONG_TYPE,
			"Cannot write %s to a typed %s property; expected an object" % [
				type_string(typeof(value)), label,
			],
		)
		return ErrorCodes.prefix_message(err, prefix)
	var key_type := slot_value.get_typed_key_builtin() if slot_value.is_typed_key() else TYPE_NIL
	var value_type := (
		slot_value.get_typed_value_builtin() if slot_value.is_typed_value() else TYPE_NIL
	)
	var out := slot_value.duplicate()
	out.clear()
	var in_dict: Dictionary = value
	for raw_key in in_dict.keys():
		var key_prefix := (
			'key "%s"' % str(raw_key) if prefix.is_empty()
			else '%s key "%s"' % [prefix, str(raw_key)]
		)
		var key: Variant = _coerce_typed_dict_key(raw_key, key_type, label, key_prefix)
		if key is Dictionary:
			## Scalar-only key coercion never returns a legit Dictionary key,
			## so a Dictionary here is unambiguously the error envelope.
			return key
		var raw_value: Variant = in_dict[raw_key]
		var coerced: Variant
		if value_type == TYPE_NIL:
			## Untyped value side (e.g. Dictionary[String, Variant]).
			coerced = raw_value
		elif value_type == TYPE_OBJECT:
			coerced = _coerce_object_element(raw_value, key_prefix, depth)
			if coerced is Dictionary:
				return coerced
			if coerced != null and not _object_conforms(
				coerced,
				slot_value.get_typed_value_class_name(),
				slot_value.get_typed_value_script(),
			):
				var conform_err := ErrorCodes.make(
					ErrorCodes.WRONG_TYPE,
					"value is %s, which is not a %s" % [
						(coerced as Object).get_class(),
						_object_type_label(
							slot_value.get_typed_value_class_name(),
							slot_value.get_typed_value_script(),
						),
					],
				)
				return ErrorCodes.prefix_message(conform_err, key_prefix)
		else:
			coerced = _coerce_value(raw_value, value_type)
			# godot-ai-cli fork patch: Variant 显式标注（demo 工程把 INFERRED_DECLARATION 视为错误）。
			var value_err: Variant = _check_coerced(coerced, value_type, key_prefix)
			if value_err != null:
				return value_err
			if coerced == null:
				var null_err := ErrorCodes.make(
					ErrorCodes.WRONG_TYPE,
					"cannot store null as a %s value in %s" % [type_string(value_type), label],
				)
				return ErrorCodes.prefix_message(null_err, key_prefix)
		out[key] = coerced
	if out.size() != in_dict.size():
		## Two input keys collapsing onto one coerced key ("1" and "01" both
		## parse to int 1) would silently lose an entry — refuse instead.
		var collide_err := ErrorCodes.make(
			ErrorCodes.WRONG_TYPE,
			"%s keys collide after coercion (%d of %d entries landed)" % [
				label, out.size(), in_dict.size(),
			],
		)
		return ErrorCodes.prefix_message(collide_err, prefix)
	return out


## Coerce one JSON-object key onto a typed Dictionary's key slot. JSON keys
## are always Strings, so int/float/StringName key types accept exactly the
## strings that parse cleanly; everything else fails closed naming the key.
## Object/compound key types are unreachable from JSON and refuse loudly.
static func _coerce_typed_dict_key(
	raw_key: Variant, key_type: int, label: String, key_prefix: String
) -> Variant:
	if key_type == TYPE_NIL or typeof(raw_key) == key_type:
		return raw_key
	if raw_key is String:
		var key_str := raw_key as String
		match key_type:
			TYPE_STRING_NAME:
				return StringName(key_str)
			TYPE_INT:
				if key_str.is_valid_int():
					return int(key_str)
			TYPE_FLOAT:
				if key_str.is_valid_float():
					return float(key_str)
		## String key that didn't parse: JSON object keys are ALWAYS strings,
		## so blaming the String-ness would imply the caller could somehow
		## send a non-string key — name the expected key type instead.
		var parse_err := ErrorCodes.make(
			ErrorCodes.WRONG_TYPE,
			"key does not parse as %s (the %s key type)" % [type_string(key_type), label],
		)
		return ErrorCodes.prefix_message(parse_err, key_prefix)
	if raw_key is float and key_type == TYPE_INT and is_equal_approx(raw_key, roundf(raw_key)):
		## Whole JSON numbers arrive as floats through some non-JSON callers.
		return int(raw_key)
	var err := ErrorCodes.make(
		ErrorCodes.WRONG_TYPE,
		"cannot use %s as a %s key" % [type_string(typeof(raw_key)), label],
	)
	return ErrorCodes.prefix_message(err, key_prefix)


## "Dictionary[String, int]" / "Dictionary[int, Texture2D]" — for error
## messages. Untyped sides read as Variant.
static func _typed_dictionary_label(slot_value: Dictionary) -> String:
	var key_label := "Variant"
	if slot_value.is_typed_key():
		key_label = (
			_object_type_label(
				slot_value.get_typed_key_class_name(), slot_value.get_typed_key_script()
			)
			if slot_value.get_typed_key_builtin() == TYPE_OBJECT
			else type_string(slot_value.get_typed_key_builtin())
		)
	var value_label := "Variant"
	if slot_value.is_typed_value():
		value_label = (
			_object_type_label(
				slot_value.get_typed_value_class_name(), slot_value.get_typed_value_script()
			)
			if slot_value.get_typed_value_builtin() == TYPE_OBJECT
			else type_string(slot_value.get_typed_value_builtin())
		)
	return "Dictionary[%s, %s]" % [key_label, value_label]


## Class/script display name for an object-typed constraint side.
static func _object_type_label(cls_name: StringName, script: Variant) -> String:
	var cls := String(cls_name)
	if script is Script and not String((script as Script).get_global_name()).is_empty():
		cls = String((script as Script).get_global_name())
	return cls if not cls.is_empty() else "Object"


func get_node_properties(params: Dictionary) -> Dictionary:
	var resolved := _resolve_node(params)
	if resolved.has("error"):
		return resolved
	var node: Node = resolved.node
	var node_path: String = resolved.path
	var scene_root: Node = resolved.scene_root

	# Optional token-reducing filter: `fields` restricts the response to a
	# named subset. Defaults off (empty), so existing callers see the full
	# dump unchanged. The MCP tool types this as a list, but batch_execute and
	# raw callers bypass that, so validate the shape here before iterating.
	var fields_param: Variant = params.get("fields", [])
	if fields_param == null:
		fields_param = []
	if not (fields_param is Array):
		return ErrorCodes.make(
			ErrorCodes.INVALID_PARAMS,
			"'fields' must be an array of property names, got %s (%s)" % [
				type_string(typeof(fields_param)), str(fields_param),
			],
		)
	var field_filter := {}
	for f in fields_param:
		## Property names are strings on the wire; anything else is a
		## malformed filter (e.g. [123] or [["fov"]]) — reject rather than
		## silently stringify into a filter that matches nothing (#123/#126:
		## strict within the accepted shape). StringName is allowed for
		## editor-side callers.
		if not (f is String or f is StringName):
			return ErrorCodes.make(
				ErrorCodes.INVALID_PARAMS,
				"'fields' elements must be property-name strings, got %s in %s" % [
					type_string(typeof(f)), str(fields_param),
				],
			)
		field_filter[str(f)] = true
	var use_field_filter := not field_filter.is_empty()

	var properties: Array[Dictionary] = []
	var editor_property_count := 0
	var matched_fields := {}
	for prop in node.get_property_list():
		var usage: int = prop.get("usage", 0)
		if not (usage & PROPERTY_USAGE_EDITOR):
			continue
		editor_property_count += 1
		if use_field_filter:
			if not field_filter.has(prop.name):
				continue
			matched_fields[prop.name] = true
		# Null reads are values, not omissions: `script` on an unscripted node
		# and unset Resource slots (mesh, material, …) read back null and must
		# appear as "value": null with their declared type, so callers can tell
		# "Object-typed, currently unset" from "doesn't exist" (#771).
		properties.append({
			"name": prop.name,
			"type": type_string(prop.type),
			"value": _serialize_slot(node.get(prop.name), scene_root),
		})
	# Requested names that matched no editor-visible property — distinguishes
	# "you asked for something that doesn't exist" from "exists and is null".
	var unknown_fields: Array[String] = []
	for f in field_filter:
		if not matched_fields.has(f):
			unknown_fields.append(f)
	return {
		"data": {
			"path": node_path,
			"node_type": node.get_class(),
			"properties": properties,
			"count": properties.size(),
			# Total editor-visible properties before field filtering, so a
			# caller that passed `fields` knows how many were withheld.
			# Invariant: an unfiltered call returns every editor-visible
			# property, so count == total_count; only the `fields` filter
			# can make count < total_count.
			"total_count": editor_property_count,
			"unknown_fields": unknown_fields,
		}
	}


func get_children(params: Dictionary) -> Dictionary:
	var resolved := _resolve_node(params)
	if resolved.has("error"):
		return resolved
	var node: Node = resolved.node
	var node_path: String = resolved.path
	var scene_root: Node = resolved.scene_root

	var children: Array[Dictionary] = []
	for child in node.get_children():
		children.append({
			"name": child.name,
			"type": child.get_class(),
			"path": McpScenePath.from_node(child, scene_root),
			"children_count": child.get_child_count(),
		})
	return {
		"data": {
			"parent_path": node_path,
			"children": children,
			"count": children.size(),
		}
	}


func get_groups(params: Dictionary) -> Dictionary:
	var resolved := _resolve_node(params)
	if resolved.has("error"):
		return resolved
	var node: Node = resolved.node
	var node_path: String = resolved.path

	var groups: Array[String] = []
	for group in node.get_groups():
		# Skip internal groups (start with underscore)
		if not str(group).begins_with("_"):
			groups.append(str(group))
	return {
		"data": {
			"path": node_path,
			"groups": groups,
			"count": groups.size(),
		}
	}


## Validate path param, resolve to node. Returns dict with node/path/scene_root
## on success, or an error dict (has "error" key) on failure. Thin wrapper
## around the shared `McpNodeValidator.resolve_or_error` helper (audit-v2 #20).
func _resolve_node(params: Dictionary, for_write: bool = false) -> Dictionary:
	return McpNodeValidator.resolve_or_error(
		params.get("path", ""), "path", params.get("scene_file", ""), for_write,
	)


## Reject operations targeting the scene root. Returns an INVALID_PARAMS error
## dict with "Cannot <op> the scene root", or null if `node` is not the root.
static func _reject_if_scene_root(node: Node, scene_root: Node, op: String) -> Variant:
	if node == scene_root:
		return ErrorCodes.make(ErrorCodes.INVALID_PARAMS, "Cannot %s the scene root" % op)
	return null


## Convert a Godot Variant to a JSON-safe value. Compound geometry types
## (AABB, Rect2, Transforms, …) and packed arrays serialize as structured
## dicts/arrays so agents can inspect fields instead of parsing Godot's
## debug repr — see issue #214.
static func _serialize_value(value: Variant) -> Variant:
	return VariantSerializer.serialize(value)
