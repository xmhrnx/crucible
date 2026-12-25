# Crucible on Android, iPhone and iPad

Run image generation models on your mobile device. Download one of five [models](#models), or import your own checkpoint. Once the model is on your device, you can generate images from text and edit photos offline.

| Device | Build target | Inference |
| --- | --- | --- |
| Android 7 or newer | 64-bit ARM (arm64-v8a) or Intel/AMD (x86_64) | CPU. No vendor GPU driver or Vulkan requirement for inference. |
| iPhone and iPad | iOS or iPadOS 15 or newer, arm64 | Metal and Accelerate |

These are build targets. Available memory, storage and heat limits determine which models will run. Even on high-memory devices the OS may terminate an app under memory pressure. Android requires a 64-bit OS. On-device video generation, the MLX and Torch workers, the manifest editor and the web server remain desktop features.

## Models

| Model | Download | Steps | Use it for |
| --- | --- | --- | --- |
| SDXS 512 | 0.7 GB | 1 | The fastest images, on any device. Text to image only. |
| DreamShaper 8 LCM | 1.8 GB | 4 | Better quality, photo editing and inpainting |
| Stable Diffusion 1.5 | 1.8 GB | 12 | LoRAs and negative prompts |
| DreamShaper XL Turbo | 2.8 GB | 5 | Sharper 768 × 768 images, on high-memory devices |
| SDXL Base 1.0 | 6.9 GB | 16 | SDXL LoRAs, on high-memory devices |

Time per image grows with steps and image size. A CFG scale above 1 doubles the work of each step. SDXS and DreamShaper 8 LCM default to 1.

All of them turn the result into pixels with a tiny decoder (TAESD) of about 10 MB, because the full one takes a phone's processor longer than sampling. Fine texture can be slightly softer. For full decoding, import a manifest without `preview_decoder` and with `vae_tiling` on.

The model stays in memory for two minutes after an image, so the next one starts sooner. Crucible frees it when you switch to another app.

On 64-bit ARM, the Android app picks its matrix code at startup from three builds: baseline, dot product (most phones since about 2019) and int8 matrix multiply (most high-end phones since about 2022).

## Use another computer or a cloud service

Open **Settings → Remote models** to [connect to a desktop running Crucible, ComfyUI or a cloud provider](../README.md#remote-models). Allow local network access when prompted. Choose a nearby Crucible address or enter your own. Name the connection and tap **Save** to store the credential on your device. Tap **Connect**. For Crucible’s built-in HTTPS server, compare the fingerprint with **Settings → Web access** on the computer. Tap **Trust and save** only if they match. To add another server, tap **New connection** or select another saved profile. Both remain connected and **Models** shows each model's connection name.

You can generate images and videos without downloading the model to your device. Keep Crucible open while it waits for results. Tap **Share or save** to export a finished image or video.

## Workflows

Open **Workflows** to [chain prompt enhancement, generation and editing](../README.md#workflows).
Choose **Add model** for each generation step. On a phone, tap a step to
edit it and use **Steps** to return to the sequence. Drag the grips to reorder.
Use a connected server for video generation. Keep Crucible open during the run.

## Prompt enhancers

Open **Settings → Prompt enhancers → Add enhancer** to [connect a text model](../README.md#enhance-a-prompt).
Choose **Ollama**, **LM Studio** or **OpenAI-compatible API**. For a server on
your computer, replace the loopback address with that computer’s network
address. Enter an API key if required. Tap **Save** to keep a named enhancer,
then **Connect** to use it in Create or Workflows.

## Try it

Check [Mobile builds](https://github.com/xmhrnx/crucible/actions/workflows/mobile.yml) for Android test APKs. Download the Android artifact from a successful run, extract it and open the APK on the device. A debug build has a different signing key from a release build. Export any images you want to keep before uninstalling. Installing on an iPhone or iPad requires a build signed for the device. On an Apple silicon Mac with Xcode, extract the **ios-simulator** artifact and drag Crucible.app onto a running iPhone or iPad simulator.

1. Open **Models** and select **SDXS 512**. Download its weights in **Create**. Allow about 0.7 GB of storage plus room for outputs. **Models → Downloads** shows progress. See [Models](#models) for the others.
2. Enter a prompt and start at 512 × 512 with a single image. Tap **Generate**. Keep the app open while downloading or generating. Lower the thread count in Settings if the device gets hot.
3. Open **History**, select an image and share or save it outside the app. Completed outputs stay in app storage until removed. Picked input images are temporary copies for the current session.

Once the weights are present, generation works offline. **Models** also accepts a single-file SD 1.x or SDXL checkpoint through the system picker. Allow space for a private copy. The first use downloads the 10 MB decoder. For **Import JSON**, use a trusted stable-diffusion.cpp image manifest with downloadable components. Paths on a desktop computer are unavailable on a phone.

## Build locally

Install Go as specified in [go.mod](../go.mod), Git and CMake (3.31 recommended). From the repository root run the following command.

```sh
go install github.com/xmhrnx/giode/v2/cli/cmd/giode@v2.0.27-alpha.1
```

The build script initializes stable-diffusion.cpp and ggml from the pinned submodules. When updating an existing checkout, sync both submodules to the pinned revisions before building. Set `JOBS` to adjust C++ build parallelism. The ARM Android build compiles the CPU backend three times and joins the copies with `scripts/android-cpu-variants.sh`. Mobile builds link the engine directly into the application. There is no separate desktop worker process to isolate native crashes.

### Android

Install JDK 21, Android SDK platform 35, build tools 35.0.0 and NDK r28c. Set `ANDROID_HOME` to the SDK directory.

```sh
export ANDROID_NDK_ROOT="$ANDROID_HOME/ndk/28.2.13676358"
scripts/build-mobile-engine.sh android
giode build android
adb install -r dist/android/Crucible.apk
```

For an ARM-only build, use `scripts/build-mobile-engine.sh android arm64` followed by `giode build -arch arm64 android`.

### iPhone and iPad

On a Mac with Xcode and the iOS SDK installed, import your signing identity into Keychain and use a provisioning profile for `app.crucible.desktop`.

```sh
scripts/build-mobile-engine.sh ios arm64
GIODE_IOS_PROFILE=/path/to/app.mobileprovision giode build -arch arm64 ios
```

For an Apple silicon simulator, boot the desired simulator and run the following commands. Rerun the engine script when switching between simulator and device because their SDKs differ.

```sh
scripts/build-mobile-engine.sh ios-sim arm64
giode build -arch arm64 ios-sim
xcrun simctl install booted dist/ios/Crucible.app
xcrun simctl launch booted app.crucible.desktop
```

## Packaging

Publishing a release runs the mobile jobs inside the [release workflow](https://github.com/xmhrnx/crucible/actions/workflows/release.yml). You can also run **Mobile** manually for Android, iOS or both. With `ANDROID_KEYSTORE_BASE64` and `GIODE_KEYSTORE_PASS` configured it signs the APK and attaches it to a published release. Otherwise the debug APK stays in the run artifacts. Apple device builds use `IOS_CERT_BASE64`, `IOS_CERT_PASS`, `IOS_PROFILE_BASE64` and optionally `IOS_TEAM_ID`. Without signing material the workflow targets the simulator. It does not submit apps to either store.

The mobile icons and Apple launch image come from [mark.svg](../assets/mobile/mark.svg). Regenerate them with `scripts/mobile-icons.sh` and librsvg. Giode configures the native splash screens in [giode.toml](../giode.toml).
