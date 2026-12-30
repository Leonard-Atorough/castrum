// Package audio provides backend-independent playback for game audio.
//
// Create a [Player] from a [Source] and [Settings] and attach it to an entity
// for persistent playback. A source may contain one [Track] or a sequence
// from [Tracks]. Use [OneShot] or [OneShotAt] for temporary, non-looping
// playback. [Finished] reports individual track completions; [Player.Completed]
// reports when a non-repeating sequence has finished.
//
// The game's audio system runs in Frame.Present. It applies player settings
// and [Mixer] master and bus controls, advances fades, and reconciles playback
// through the [Controller] attached to [Backend]. Without a controller, fades
// advance but players are not reconciled. The ebitrun runner attaches a
// controller for playback.
//
// For listener-relative sound, enable [Settings.Spatial] and configure a
// [Listener]. [Preferences] holds serializable mixer levels but does not apply
// them to the mixer.
package audio
