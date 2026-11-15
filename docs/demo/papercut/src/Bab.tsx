// Kartu bab sebelum tiap rekaman: nomor sobek besar, judul, dan penanda bahwa yang menyusul rekaman nyata.
import React from 'react';
import {useCurrentFrame} from 'remotion';
import {C} from './lib/tokens';
import {CameraPush, Pill, PopIn} from './lib/paper/kit';
import {TornTag, TornTitle} from './lib/paper/hook';
import {Frame, Room16, Sfx} from './parts';
import {partFrames} from './vo';

export const BAB = [
  {n: 1, title: ['Daftar', 'dan', 'bayar'], color: 'slate'},
  {n: 2, title: ['Tiket', 'terbit'], color: 'teal'},
  {n: 3, title: ['Pindai', 'QR', 'di', 'gerbang'], color: 'purple'},
  {n: 4, title: ['Hadir', 'dan', 'sertifikat'], color: 'mustard'},
  {n: 5, title: ['View', '360', 'dan', 'audit', 'trail'], color: 'dusk'},
] as const;

export const Bab: React.FC<{n: number}> = ({n}) => {
  const f = useCurrentFrame();
  const b = BAB[n - 1];
  const dur = partFrames(`bab${n}`);
  return (
    <Frame dur={dur}>
      <CameraPush dur={dur} to={1.06}>
        <Room16 color={b.color} floorY={930} />
        <PopIn at={3} seed={`n${n}`} origin="960px 330px">
          <Sfx at={3} name="pop" volume={0.4} />
          <div style={{position: 'absolute', left: 0, right: 0, top: 200, display: 'flex', justifyContent: 'center'}}>
            <TornTag word={`0${n}`} hot size={210} seed={`bab${n}`} />
          </div>
        </PopIn>
        <PopIn at={9} seed={`t${n}`} origin="960px 640px">
          <Sfx at={9} name="pop" volume={0.4} />
          <div style={{position: 'absolute', left: 0, right: 0, top: 560, display: 'flex', justifyContent: 'center'}}>
            <TornTitle lines={[[...b.title]]} size={96} seed={`bt${n}`} step={Math.floor(f / 2)} />
          </div>
        </PopIn>
        <PopIn at={16} seed={`r${n}`} origin="960px 830px">
          <Sfx at={16} name="pop" volume={0.4} />
          <Pill x={960} y={830} text="REKAMAN NYATA DARI APLIKASI" bg={C.ink} size={28} />
        </PopIn>
      </CameraPush>
    </Frame>
  );
};
