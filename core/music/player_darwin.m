//go:build darwin

#import <Foundation/Foundation.h>
#import <AVFoundation/AVFoundation.h>
#import <AudioToolbox/AudioToolbox.h>
#import <CoreAudio/CoreAudio.h>

extern void goMusicTrackFinished(void);

@interface ForgeMusicDelegate : NSObject <AVAudioPlayerDelegate>
@property (nonatomic, strong) AVAudioPlayer *player;
@end

@implementation ForgeMusicDelegate
- (void)audioPlayerDidFinishPlaying:(AVAudioPlayer *)player successfully:(BOOL)flag {
	if (flag && player == self.player) {
		dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
			goMusicTrackFinished();
		});
	}
}
@end

static ForgeMusicDelegate *gDelegate = nil;

static void ensureDelegate(void) {
	if (gDelegate == nil) {
		gDelegate = [[ForgeMusicDelegate alloc] init];
	}
}

int forge_music_play(const char *cpath) {
	@autoreleasepool {
		ensureDelegate();
		if (gDelegate.player != nil) {
			gDelegate.player.delegate = nil;
			[gDelegate.player stop];
			gDelegate.player = nil;
		}
		if (cpath == NULL) {
			return -1;
		}
		NSString *path = [NSString stringWithUTF8String:cpath];
		NSURL *url = [NSURL fileURLWithPath:path];
		NSError *err = nil;
		AVAudioPlayer *p = [[AVAudioPlayer alloc] initWithContentsOfURL:url error:&err];
		if (p == nil || err != nil) {
			return -1;
		}
		p.delegate = gDelegate;
		// Keep digital headroom at 1.0 so macOS system DAC/speaker DSP handles volume smoothly.
		p.volume = 1.0f;
		[p prepareToPlay];
		if (![p play]) {
			return -1;
		}
		gDelegate.player = p;
		return 0;
	}
}

void forge_music_pause(void) {
	@autoreleasepool {
		if (gDelegate != nil && gDelegate.player != nil) {
			[gDelegate.player pause];
		}
	}
}

void forge_music_resume(void) {
	@autoreleasepool {
		if (gDelegate != nil && gDelegate.player != nil) {
			[gDelegate.player play];
		}
	}
}

void forge_music_stop(void) {
	@autoreleasepool {
		if (gDelegate != nil && gDelegate.player != nil) {
			gDelegate.player.delegate = nil;
			[gDelegate.player stop];
			gDelegate.player = nil;
		}
	}
}

static AudioDeviceID getDefaultOutputDevice(void) {
	AudioDeviceID devID = kAudioObjectUnknown;
	UInt32 size = sizeof(devID);
	AudioObjectPropertyAddress addr = {
		kAudioHardwarePropertyDefaultOutputDevice,
		kAudioObjectPropertyScopeGlobal,
		kAudioObjectPropertyElementMain
	};
	if (AudioObjectGetPropertyData(kAudioObjectSystemObject, &addr, 0, NULL, &size, &devID) != noErr) {
		return kAudioObjectUnknown;
	}
	return devID;
}

int forge_get_system_volume(void) {
	AudioDeviceID devID = getDefaultOutputDevice();
	if (devID == kAudioObjectUnknown) {
		return -1;
	}
	Float32 vol = 0.0f;
	UInt32 size = sizeof(vol);
	AudioObjectPropertyAddress addr = {
		kAudioHardwareServiceDeviceProperty_VirtualMainVolume,
		kAudioDevicePropertyScopeOutput,
		kAudioObjectPropertyElementMain
	};
	if (AudioObjectGetPropertyData(devID, &addr, 0, NULL, &size, &vol) != noErr) {
		return -1;
	}
	int pct = (int)(vol * 100.0f + 0.5f);
	if (pct < 0) pct = 0;
	if (pct > 100) pct = 100;
	return pct;
}

int forge_set_system_volume(int pct) {
	if (pct < 0) pct = 0;
	if (pct > 100) pct = 100;
	AudioDeviceID devID = getDefaultOutputDevice();
	if (devID == kAudioObjectUnknown) {
		return -1;
	}
	Float32 vol = (Float32)pct / 100.0f;
	AudioObjectPropertyAddress addr = {
		kAudioHardwareServiceDeviceProperty_VirtualMainVolume,
		kAudioDevicePropertyScopeOutput,
		kAudioObjectPropertyElementMain
	};
	if (AudioObjectSetPropertyData(devID, &addr, 0, NULL, sizeof(vol), &vol) != noErr) {
		return -1;
	}
	return 0;
}
