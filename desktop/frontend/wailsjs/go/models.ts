export namespace backend {
	
	export class HealthInfo {
	    status: string;
	    host: string;
	    port: number;
	    lan_ips: string[];
	    urls: string[];
	    ffmpeg_available: boolean;
	    ffprobe_available: boolean;
	
	    static createFrom(source: any = {}) {
	        return new HealthInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.lan_ips = source["lan_ips"];
	        this.urls = source["urls"];
	        this.ffmpeg_available = source["ffmpeg_available"];
	        this.ffprobe_available = source["ffprobe_available"];
	    }
	}

}

