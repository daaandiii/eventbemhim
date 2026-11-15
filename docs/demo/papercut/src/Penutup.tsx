// Penutup: repositori di laptop kertas, cap PROTOTIPE (jujur: belum dipakai kegiatan nyata), lalu terima kasih.
import React from 'react';
import {useCurrentFrame} from 'remotion';
import {C, FONT} from './lib/tokens';
import {Card, CameraPush, Pill, PopIn, StampMark} from './lib/paper/kit';
import {TornTitle} from './lib/paper/hook';
import {AppWindow, Laptop} from './lib/ui/ui';
import {Banner16, Frame, Room16, Sfx} from './parts';
import {cue, partFrames} from './vo';

const P = 'penutup';
const DUR = partFrames(P);

export const Penutup: React.FC = () => {
  const f = useCurrentFrame();
  const proto = cue(P, 'c1', 'prototipe'), thanks = cue(P, 'c2');
  return (
    <Frame dur={DUR}>
      <CameraPush dur={DUR} to={1.05} origin="40% 50%">
        <Room16 color="teal" floorY={900} />
        <PopIn at={cue(P, 'c1')} seed="laptop" origin="560px 520px">
          <Sfx at={cue(P, 'c1')} name="pop" volume={0.4} />
          <Laptop x={170} y={250} w={780} h={480}>
            <AppWindow w={744} h={444} title="github.com/daaandiii/eventbemhim">
              <Card x={40} y={40} w={420} h={60} lines={1} seed="r1" color={C.screenHi} />
              <div style={{position: 'absolute', left: 60, top: 54, fontFamily: FONT.mono, fontSize: 26, color: C.screenText}}>README.md</div>
              {['backend/', 'absensi/', 'web/', 'docs/'].map((d, i) => (
                <div key={d} style={{position: 'absolute', left: 60, top: 140 + i * 52, fontFamily: FONT.mono, fontSize: 28, color: C.screenDim}}>{d}</div>
              ))}
            </AppWindow>
          </Laptop>
        </PopIn>
        <StampMark at={proto} x={720} y={560} text="PROTOTIPE" color={C.amber} size={70} rot={-8} />
      <Sfx at={proto} name="stamp" volume={0.6} />
        <PopIn at={thanks} seed="tk" origin="1440px 470px">
          <Sfx at={thanks} name="pop" volume={0.4} />
          <div style={{position: 'absolute', left: 1010, width: 860, top: 330, display: 'flex', justifyContent: 'center'}}>
            <TornTitle lines={[['Terima'], ['kasih']]} hot={['kasih']} size={120} seed="tk" step={Math.floor(f / 2)} />
          </div>
        </PopIn>
        <PopIn at={thanks + 8} seed="kel" origin="1440px 720px">
          <Sfx at={thanks + 8} name="pop" volume={0.4} />
          <Pill x={1440} y={720} text="KELOMPOK 3" bg={C.ink} size={34} />
          <Pill x={1440} y={790} text="Arsitektur dan Integrasi Sistem, UNIPI" bg={C.cream} color={C.ink} size={24} />
        </PopIn>
      </CameraPush>
      <Banner16 text="Kode lengkap di GitHub" at={cue(P, 'c1') + 4} seed="p" />
    </Frame>
  );
};
