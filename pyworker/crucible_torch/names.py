"""Crucible's sampler and scheduler names (stable-diffusion.cpp's) in
ComfyUI's vocabulary."""

SAMPLERS = {
    "euler": "euler",
    "euler_a": "euler_ancestral",
    "heun": "heun",
    "dpm2": "dpm_2",
    "dpm++2s_a": "dpmpp_2s_ancestral",
    "dpm++2m": "dpmpp_2m",
    "dpm++2mv2": "dpmpp_2m",
    "ipndm": "ipndm",
    "ipndm_v": "ipndm_v",
    "lcm": "lcm",
    "ddim_trailing": "ddim",
    "tcd": "lcm",
    "res_multistep": "res_multistep",
}

SCHEDULERS = {
    "discrete": "normal",
    "default": "simple",
    "karras": "karras",
    "exponential": "exponential",
    "sgm_uniform": "sgm_uniform",
    "simple": "simple",
    "kl_optimal": "kl_optimal",
    "beta": "beta",
    "linear_quadratic": "linear_quadratic",
    # MiniMax-H3-Image: ComfyUI maps the stock schedule at 6 steps onto the
    # distilled sigma grid itself.
    "minimax-h3-image": "simple",
}


def sampler(name, known):
    name = SAMPLERS.get(name or "euler", name or "euler")
    return name if name in known else "euler"


def scheduler(name, known):
    name = SCHEDULERS.get(name or "simple", name or "simple")
    return name if name in known else "simple"
