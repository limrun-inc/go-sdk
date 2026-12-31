# Record an Android emulator

Records browser navigation and a Home key press, then downloads `android-video.mp4` to the repository root. It closes the client and deletes the instance on completion or interruption.

Run from the repository root with Go 1.25+ and `LIM_API_KEY` set:

```sh
go run ./examples/android-video-recording
```

The key calls are `StartRecording(ctx, nil)` and `StopRecording(ctx, &android.RecordingDestination{LocalPath: "android-video.mp4"})`. Let the scenario finish to save the video.

[TypeScript counterpart](https://github.com/limrun-inc/lim/tree/main/examples/android-video-recording) · [All examples](../README.md)
