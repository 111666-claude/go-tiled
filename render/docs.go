// Package render can be used to render parsed map to image.
// Currently supports only orthogonal rendering out-of-the-box.
//
// Object groups can be drawn as tile objects (RenderObjectGroup) or, when a
// preview of collision shapes and paths is needed, as outlines via
// RenderObjectGroupOutlines and RenderVisibleObjectGroupOutlines. Outlines are
// opt-in: leaving Renderer.ObjectOutlines nil and calling the regular render
// functions produces exactly the same image as before.
package render
