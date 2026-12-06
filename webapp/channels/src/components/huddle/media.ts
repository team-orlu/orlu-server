// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@orlu/client';
import type {SessionDescription} from '@orlu/types/huddles';

export type HuddleApi = Pick<Client4, 'publishHuddleTracks' | 'subscribeHuddleTracks' | 'renegotiateHuddle' | 'closeHuddleTracks'>;

export type TrackName = 'mic' | 'screen';

// A stuck TURN must not hang the queue; whatever candidates we have by then are sent.
const ICE_GATHER_TIMEOUT_MS = 3000;

// Cloudflare refuses to pull tracks (410 session_error) until our peer has connected, which takes a moment after joining.
const CONNECT_TIMEOUT_MS = 10000;

export class HuddleMedia {
    private readonly pc: RTCPeerConnection;
    private queue: Promise<unknown> = Promise.resolve();
    private closed = false;
    private readonly remote = new Map<string, {userId: string; trackName: TrackName}>();
    private micTrack?: MediaStreamTrack;
    private screenMid?: string;
    private remoteTrackCb?: (userId: string, trackName: TrackName, track: MediaStreamTrack) => void;
    private failedCb?: () => void;
    private connectedCb?: () => void;

    constructor(
        private readonly api: HuddleApi,
        private readonly huddleId: string,
        iceServers: RTCIceServer[],
        createPeer: (c: RTCConfiguration) => RTCPeerConnection = (c) => new RTCPeerConnection(c),
    ) {
        this.pc = createPeer({iceServers, bundlePolicy: 'max-bundle'});
        this.pc.addEventListener('track', (e) => {
            const r = e.transceiver.mid ? this.remote.get(e.transceiver.mid) : undefined;
            if (r) {
                this.remoteTrackCb?.(r.userId, r.trackName, e.track);
            }
        });
        this.pc.addEventListener('connectionstatechange', () => {
            if (this.pc.connectionState === 'failed') {
                this.failedCb?.();
            } else if (this.pc.connectionState === 'connected') {
                this.connectedCb?.();
            }
        });
    }

    publishMic(stream: MediaStream): Promise<void> {
        const track = stream.getAudioTracks()[0];
        if (!track) {
            return Promise.reject(new Error('huddle: stream has no audio track'));
        }
        this.micTrack = track;
        return this.enqueue(async () => {
            await this.publish(track, 'mic');
        });
    }

    publishScreen(track: MediaStreamTrack): Promise<void> {
        // Favor sharp text over smooth motion: shared screens are mostly documents and code.
        track.contentHint = 'detail';
        return this.enqueue(async () => {
            this.screenMid = await this.publish(track, 'screen');
        });
    }

    // Stops sending the screen and tells the others it's gone.
    stopScreen(): Promise<void> {
        return this.enqueue(async () => {
            const mid = this.screenMid;
            this.screenMid = undefined;
            const transceiver = this.pc.getTransceivers().find((t) => t.mid === mid);
            if (!mid || !transceiver) {
                return;
            }
            transceiver.stop();
            await this.pc.setLocalDescription(await this.pc.createOffer());
            const res = await this.api.closeHuddleTracks(this.huddleId, {mids: [mid], session_description: this.localDescription(), unpublish: 'screen'});
            if (res.session_description) {
                await this.pc.setRemoteDescription(res.session_description as RTCSessionDescriptionInit);
            }
        });
    }

    subscribe(userId: string, trackName: TrackName = 'mic'): Promise<void> {
        return this.enqueue(async () => {
            await this.waitForConnected();
            const res = await this.api.subscribeHuddleTracks(this.huddleId, {tracks: [{user_id: userId, track_name: trackName}]});

            // Map before applying the offer: the track event fires during setRemoteDescription.
            for (const t of res.tracks) {
                if (!t.error && t.mid) {
                    this.remote.set(t.mid, {userId: t.user_id, trackName});
                }
            }
            if (!res.session_description) {
                return;
            }
            await this.pc.setRemoteDescription(res.session_description as RTCSessionDescriptionInit);

            // Cloudflare may put the track on a screen m-line we paused in unsubscribe: receive on it again.
            for (const t of this.pc.getTransceivers()) {
                if (t.mid && this.remote.has(t.mid) && t.direction === 'inactive') {
                    t.direction = 'recvonly';
                }
            }
            await this.pc.setLocalDescription(await this.pc.createAnswer());
            await this.waitForIceGathering();
            await this.api.renegotiateHuddle(this.huddleId, this.localDescription());
        });
    }

    // Only closes the pulled tracks (all of the user's, or just trackName); our own mic is removed by leaving the huddle.
    unsubscribe(userId: string, trackName?: TrackName): Promise<void> {
        return this.enqueue(async () => {
            const picked = [...this.remote].filter(([, r]) => r.userId === userId && (!trackName || r.trackName === trackName));

            const mids = picked.map(([mid]) => mid);
            if (!mids.length) {
                return;
            }

            // A screen's m-line is only paused: stopping it lets Chrome rewrite its header extension IDs, and when
            // Cloudflare reuses it for the next share Chrome rejects the offer and the SFU session gets stuck.
            const screens = new Set(picked.filter(([, r]) => r.trackName === 'screen').map(([mid]) => mid));
            for (const t of this.pc.getTransceivers()) {
                if (t.mid && screens.has(t.mid)) {
                    t.direction = 'inactive';
                } else if (t.mid && mids.includes(t.mid)) {
                    t.stop();
                }
            }
            await this.pc.setLocalDescription(await this.pc.createOffer());
            const res = await this.api.closeHuddleTracks(this.huddleId, {mids, session_description: this.localDescription()});
            if (res.session_description) {
                await this.pc.setRemoteDescription(res.session_description as RTCSessionDescriptionInit);
            }
            mids.forEach((mid) => this.remote.delete(mid));
        });
    }

    // Swaps the published mic for another device without renegotiating; the mute state carries over.
    async replaceMic(track: MediaStreamTrack): Promise<void> {
        const sender = this.pc.getSenders().find((s) => s.track && s.track === this.micTrack);
        if (!sender) {
            throw new Error('huddle: no published mic');
        }
        track.enabled = this.micTrack!.enabled;
        await sender.replaceTrack(track);
        this.micTrack = track;
    }

    setMuted(muted: boolean) {
        if (this.micTrack) {
            this.micTrack.enabled = !muted;
        }
    }

    onRemoteTrack(cb: (userId: string, trackName: TrackName, track: MediaStreamTrack) => void) {
        this.remoteTrackCb = cb;
    }

    onConnectionFailed(cb: () => void) {
        this.failedCb = cb;
    }

    onConnected(cb: () => void) {
        this.connectedCb = cb;
    }

    close() {
        this.closed = true;
        this.remote.clear();
        this.pc.close();
    }

    // Runs inside the queue; returns the new track's mid.
    private async publish(track: MediaStreamTrack, trackName: TrackName): Promise<string> {
        const transceiver = this.pc.addTransceiver(track, {direction: 'sendonly'});
        await this.pc.setLocalDescription(await this.pc.createOffer());
        await this.waitForIceGathering();
        const res = await this.api.publishHuddleTracks(this.huddleId, {
            session_description: this.localDescription(),
            tracks: [{mid: transceiver.mid!, track_name: trackName}],
        });
        const failed = res.tracks.find((t) => t.error);
        if (failed) {
            throw new Error(`huddle: publish failed: ${failed.error}`);
        }
        if (res.session_description) {
            await this.pc.setRemoteDescription(res.session_description as RTCSessionDescriptionInit);
        }
        return transceiver.mid!;
    }

    private enqueue<T>(fn: () => Promise<T>): Promise<T> {
        const run = this.queue.then(async () => {
            if (this.closed) {
                throw new Error('huddle: media closed');
            }
            try {
                return await fn();
            } catch (e) {
                // Leave signaling stable so the next operation can start a fresh exchange.
                if (!this.closed && this.pc.signalingState !== 'stable') {
                    await this.pc.setLocalDescription({type: 'rollback'}).catch(() => undefined);
                }
                throw e;
            }
        });
        this.queue = run.catch(() => undefined);
        return run;
    }

    // Gives up quietly after the timeout; the pull then fails and is retried on the next participant change.
    private waitForConnected(): Promise<void> {
        if (this.pc.connectionState === 'connected') {
            return Promise.resolve();
        }
        return new Promise((resolve) => {
            const done = () => {
                clearTimeout(timer);
                this.pc.removeEventListener('connectionstatechange', check);
                resolve();
            };
            const check = () => {
                if (this.pc.connectionState === 'connected' || this.pc.connectionState === 'failed') {
                    done();
                }
            };
            const timer = setTimeout(done, CONNECT_TIMEOUT_MS);
            this.pc.addEventListener('connectionstatechange', check);
        });
    }

    private waitForIceGathering(): Promise<void> {
        if (this.pc.iceGatheringState === 'complete') {
            return Promise.resolve();
        }
        return new Promise((resolve) => {
            const done = () => {
                clearTimeout(timer);
                this.pc.removeEventListener('icegatheringstatechange', check);
                resolve();
            };
            const check = () => {
                if (this.pc.iceGatheringState === 'complete') {
                    done();
                }
            };
            const timer = setTimeout(done, ICE_GATHER_TIMEOUT_MS);
            this.pc.addEventListener('icegatheringstatechange', check);
        });
    }

    private localDescription(): SessionDescription {
        const d = this.pc.localDescription!;
        return {type: d.type, sdp: d.sdp};
    }
}
